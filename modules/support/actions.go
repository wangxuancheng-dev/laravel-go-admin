package support

import (
	"context"
	"strconv"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/str"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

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
	// IP, Agent (User-Agent) and Page (where they came from) are kept for
	// agents; empty is left out.
	IP, Agent, Page string
}

// from records r's address and browser, and the page the visitor came from.
func (in startInput) from(r *web.Request, page string) startInput {
	in.IP, in.Agent, in.Page = r.IP(), str.Limit(r.Header.Get("User-Agent"), 250), str.Limit(page, 250)
	return in
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func start(ctx context.Context, in startInput, s Settings) (Conversation, error) {
	agentID, err := pickAgent(ctx, s)
	if err != nil {
		return Conversation{}, err
	}
	now := date.Now(ctx)
	c := Conversation{
		VisitorName: in.Name, VisitorEmail: in.Email, VisitorLanguage: in.Language,
		TenantID: in.TenantID, RequesterID: in.RequesterID, AgentID: agentID, Status: StatusOpen, LastMessageAt: &now,
		AssignedAt: assignedAt(agentID, now),
		VisitorIP:  optional(in.IP), VisitorAgent: optional(in.Agent), VisitorPage: optional(in.Page),
	}
	err = db.Transaction(ctx, func(tx context.Context) error {
		if err := model.Create(tx, &c); err != nil {
			return err
		}
		if _, err := post(tx, c, Message{Sender: FromVisitor, Body: in.Body}); err != nil {
			return err
		}
		if s.Welcome != "" {
			if _, err := post(tx, c, Message{Sender: FromBot, Body: s.Welcome}); err != nil {
				return err
			}
		}
		if agentID == nil {
			return nil
		}
		if err := joined(tx, c, *agentID, s); err != nil {
			return err
		}
		return notifyAfterCommit(tx, c, *agentID)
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
	if err := announce(ctx, c.ID); err != nil {
		return m, err
	}
	if m.Sender == FromNote || m.Sender == FromSystem || m.Sender == FromBot {
		return m, nil
	}
	chat := db.Table("support_conversations").WhereEq("id", c.ID)
	values := db.Values{"last_message_at": m.CreatedAt}
	if m.Sender == FromAgent {
		values["awaiting_since"] = nil
	}
	if _, err := chat.Update(ctx, values); err != nil {
		return m, err
	}
	if m.Sender == FromVisitor {
		if _, err := chat.WhereNull("awaiting_since").Update(ctx, db.Values{"awaiting_since": m.CreatedAt}); err != nil {
			return m, err
		}
	}
	if m.Sender == FromAgent {
		if _, err := chat.WhereNull("first_response_at").Update(ctx, db.Values{"first_response_at": m.CreatedAt}); err != nil {
			return m, err
		}
	}
	if err := remindAfterCommit(ctx, c, m); err != nil {
		return m, err
	}
	return m, translateLater(ctx, c, m)
}

// translateLater queues m's translation for the other side of c, when they
// read another language and Settings translate its side's messages.
func translateLater(ctx context.Context, c Conversation, m Message) error {
	from, to := c.VisitorLanguage, ""
	switch {
	case m.Sender == FromAgent:
		from, to = agentLanguage(ctx, *m.UserID), c.VisitorLanguage
	case c.AgentID != nil:
		to = agentLanguage(ctx, *c.AgentID)
	}
	if m.Sender == FromNote || m.Body == "" || to == "" || sameLanguage(from, to) || !translating(ctx, m.Sender) {
		return nil
	}
	return translateAfterCommit(ctx, Translate{MessageID: m.ID, Language: to})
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
		changed, err := current.Update(tx, db.Values{"agent_id": agentID, "assigned_at": date.Now(tx), "updated_at": date.Now(tx)})
		if err != nil {
			return err
		}
		if changed == 0 {
			return errTaken
		}
		first := c.AgentID == nil
		c.AgentID = &agentID
		if first {
			s, err := loadSettings(tx)
			if err != nil {
				return err
			}
			if err := joined(tx, *c, agentID, s); err != nil {
				return err
			}
		} else if err := say(tx, *c, i18n.Key("The chat was handed over to :name.", "name", userName(tx, agentID))); err != nil {
			return err
		}
		if err := announce(tx, c.ID); err != nil {
			return err
		}
		if err := translateRecent(tx, *c); err != nil {
			return err
		}
		if agentID == byID {
			return nil
		}
		return notifyAfterCommit(tx, *c, agentID)
	})
}

// translateRecent queues c's latest visitor messages for translation into
// its agent's language, when they read another one and Settings translate
// what visitors send.
func translateRecent(tx context.Context, c Conversation) error {
	if c.AgentID == nil || !translating(tx, FromVisitor) {
		return nil
	}
	lang := agentLanguage(tx, *c.AgentID)
	if sameLanguage(c.VisitorLanguage, lang) {
		return nil
	}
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
	return nil
}

// setLanguage records that c's visitor reads and writes language.
func setLanguage(ctx context.Context, c *Conversation, language string) error {
	if c.VisitorLanguage == language {
		return nil
	}
	return db.Transaction(ctx, func(tx context.Context) error {
		if err := model.Update(tx, c, db.Values{"visitor_language": language}); err != nil {
			return err
		}
		c.VisitorLanguage = language
		if err := translateRecent(tx, *c); err != nil {
			return err
		}
		return announce(tx, c.ID)
	})
}

// sendTranslated posts the agent's message m with the translation they
// checked, which the visitor reads in its place; language becomes the
// chat's.
func sendTranslated(ctx context.Context, c Conversation, m Message, translation, language string) error {
	return db.Transaction(ctx, func(tx context.Context) error {
		if err := setLanguage(tx, &c, language); err != nil {
			return err
		}
		m, err := post(tx, c, m)
		if err != nil {
			return err
		}
		return model.Create(tx, &Translation{MessageID: m.ID, Language: language, Body: translation})
	})
}

// translating reports whether Settings translate every message from sender,
// the visitor or an agent, as it arrives.
func translating(ctx context.Context, sender string) bool {
	s, err := loadSettings(ctx)
	if err != nil || s.AIProvider == "" {
		return false
	}
	return sender == FromVisitor && s.AIVisitors || sender == FromAgent && s.AIReplies
}

// closeConversation ends c, telling both sides why.
func closeConversation(ctx context.Context, c *Conversation, why i18n.Text) error {
	if err := say(ctx, *c, why); err != nil {
		return err
	}
	if err := model.Update(ctx, c, db.Values{"status": StatusClosed, "closed_at": date.Now(ctx)}); err != nil {
		return err
	}
	return announce(ctx, c.ID)
}

func assignedAt(agentID *int64, now time.Time) *time.Time {
	if agentID == nil {
		return nil
	}
	return &now
}

// joined tells c the first agent, agentID, came in, with Settings' greeting
// in their name.
func joined(ctx context.Context, c Conversation, agentID int64, s Settings) error {
	name := userName(ctx, agentID)
	if err := say(ctx, c, i18n.Key(":name joined the chat.", "name", name)); err != nil {
		return err
	}
	if s.Greeting == "" {
		return nil
	}
	_, err := post(ctx, c, Message{Sender: FromBot, UserID: &agentID, Body: strings.ReplaceAll(s.Greeting, ":name", name)})
	return err
}

// say writes a system line into c.
func say(ctx context.Context, c Conversation, line i18n.Text) error {
	body, err := line.Value()
	if err != nil {
		return err
	}
	_, err = post(ctx, c, Message{Sender: FromSystem, Body: body.(string)})
	return err
}

func userName(ctx context.Context, id int64) string {
	user, err := model.Query[models.User]().Find(ctx, id)
	if err != nil {
		return "#" + strconv.FormatInt(id, 10)
	}
	return user.Name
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

// saveRating records the visitor's verdict on c, once it has ended.
func saveRating(ctx context.Context, c *Conversation, f *RatingForm) error {
	if c.Status != StatusClosed || c.Rating != nil {
		return errNotRateable
	}
	values := db.Values{"rating": f.Rating, "rating_comment": optional(f.Comment), "rated_at": date.Now(ctx)}
	if err := model.Update(ctx, c, values); err != nil {
		return err
	}
	return announce(ctx, c.ID)
}

var errNotRateable = i18n.NewError("This chat can't be rated.")

// RatingForm is the visitor's verdict on an ended chat.
type RatingForm struct {
	Rating  int    `json:"rating"`
	Comment string `json:"comment"`
}

func (f *RatingForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Rating, rule.Required, rule.Between(1, 5)),
		rule.Field(&f.Comment, rule.Max(1000)),
	)
}
