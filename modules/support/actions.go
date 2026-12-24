package support

import (
	"context"
	"strconv"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions"
	"app/internal/i18n"
	"app/internal/tenancy"
	"app/models"
	"app/modules/settings"
	"app/notifications"
)

// errTaken refuses a change made on a stale view: another agent took or
// handed over the chat first.
var errTaken = i18n.NewError("Another agent is answering this chat. Take it over first.")

// backfill is how many of a chat's latest visitor messages are translated
// for the agent it is handed to.
const backfill = 50

type startInput struct {
	Name, Email, Language, Body string
	// TenantID and RequesterID name the tenant user starting it from their
	// console; both are nil for a visitor.
	TenantID, RequesterID *int64
}

func start(ctx context.Context, in startInput, strategy string) (Conversation, error) {
	agentID, err := pickAgent(ctx, strategy)
	if err != nil {
		return Conversation{}, err
	}
	now := date.Now(ctx)
	c := Conversation{
		VisitorName: in.Name, VisitorEmail: in.Email, VisitorLanguage: in.Language,
		TenantID: in.TenantID, RequesterID: in.RequesterID, AgentID: agentID, Status: StatusOpen, LastMessageAt: &now,
	}
	err = db.Transaction(ctx, func(tx context.Context) error {
		if err := model.Create(tx, &c); err != nil {
			return err
		}
		if _, err := post(tx, c, Message{Sender: FromVisitor, Body: in.Body}); err != nil {
			return err
		}
		if agentID != nil {
			return notifyAfterCommit(tx, c, *agentID)
		}
		return nil
	})
	return c, err
}

// post adds m to c, queues its translation into the other side's
// language, and lets the other side know: live on their open page, or by a
// reminder while they are away.
func post(ctx context.Context, c Conversation, m Message) (Message, error) {
	m.ConversationID = c.ID
	if err := model.Create(ctx, &m); err != nil {
		return m, err
	}
	if _, err := db.Table("support_conversations").WhereEq("id", c.ID).
		Update(ctx, db.Values{"last_message_at": m.CreatedAt}); err != nil {
		return m, err
	}
	if err := announce(ctx, c.ID); err != nil {
		return m, err
	}
	if err := remindAfterCommit(ctx, c, m); err != nil {
		return m, err
	}
	from, to := c.VisitorLanguage, ""
	switch {
	case m.Sender == FromAgent:
		from, to = agentLanguage(ctx, *m.UserID), c.VisitorLanguage
	case c.AgentID != nil:
		to = agentLanguage(ctx, *c.AgentID)
	}
	if m.Body == "" || to == "" || sameLanguage(from, to) || !translating(ctx) {
		return m, nil
	}
	return m, translateAfterCommit(ctx, Translate{MessageID: m.ID, Language: to})
}

// assign hands c to agentID, who has the chat's latest visitor messages
// translated into their language and is told unless they took it themselves
// (byID). It returns errTaken when c's agent changed since it was loaded.
func assign(ctx context.Context, c *Conversation, agentID, byID int64) error {
	current := db.Table("support_conversations").WhereEq("id", c.ID)
	if c.AgentID == nil {
		current = current.WhereNull("agent_id")
	} else {
		current = current.WhereEq("agent_id", *c.AgentID)
	}
	return db.Transaction(ctx, func(tx context.Context) error {
		changed, err := current.Update(tx, db.Values{"agent_id": agentID, "updated_at": date.Now(tx)})
		if err != nil {
			return err
		}
		if changed == 0 {
			return errTaken
		}
		c.AgentID = &agentID
		if err := announce(tx, c.ID); err != nil {
			return err
		}
		if lang := agentLanguage(tx, agentID); !sameLanguage(c.VisitorLanguage, lang) && translating(tx) {
			ids, err := model.Query[Message]().Where("conversation_id", "=", c.ID).Where("sender", "=", FromVisitor).
				OrderByDesc("id").Limit(backfill).Pluck[int64](tx, "id")
			if err != nil {
				return err
			}
			for _, id := range ids {
				if err := translateAfterCommit(tx, Translate{MessageID: id, Language: lang}); err != nil {
					return err
				}
			}
		}
		if agentID == byID {
			return nil
		}
		return notifyAfterCommit(tx, *c, agentID)
	})
}

// translating reports whether Settings name a provider to translate with.
func translating(ctx context.Context) bool {
	provider, err := settings.Get(ctx, keyAIProvider, "")
	return err == nil && provider != ""
}

func closeConversation(ctx context.Context, c *Conversation) error {
	if err := model.Update(ctx, c, db.Values{"status": StatusClosed}); err != nil {
		return err
	}
	return announce(ctx, c.ID)
}

// agentLanguage is the language an agent reads the console in, else the
// workspace's default.
func agentLanguage(ctx context.Context, userID int64) string {
	user, err := model.Query[models.User]().Find(ctx, userID)
	if err == nil && user.PreferredLocale() != "" {
		return user.PreferredLocale()
	}
	return string(settings.DefaultLocale(ctx))
}

// sameLanguage compares the language of two BCP 47 tags, so en-US and en
// need no translation.
func sameLanguage(a, b string) bool {
	base := func(tag string) string {
		lang, _, _ := strings.Cut(strings.ToLower(strings.ReplaceAll(tag, "_", "-")), "-")
		return lang
	}
	return base(a) == base(b)
}

func translateAfterCommit(tx context.Context, job Translate) error {
	return db.AfterCommit(tx, func(ctx context.Context) error {
		if _, err := tenancy.Dispatch(ctx, job); err != nil {
			laravel.Report(ctx, err)
		}
		return nil
	})
}

func notifyAfterCommit(tx context.Context, c Conversation, agentID int64) error {
	return db.AfterCommit(tx, func(ctx context.Context) error {
		err := actions.NotifyUser(ctx, agentID, notifications.Notice{
			Type:  NotifyAssigned,
			Title: i18n.Key("New support chat"),
			Body:  i18n.Key(":name is waiting for your reply.", "name", c.VisitorName),
			Href:  deskHref(c),
		})
		if err != nil {
			laravel.Report(ctx, err)
		}
		return nil
	})
}

// deskHref is c on its console's desk, as a notice links to it.
func deskHref(c Conversation) string {
	return "/support/chats/" + strconv.FormatInt(c.ID, 10)
}
