package support

import (
	"cmp"
	"context"
	"errors"
	"strconv"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"

	"app/actions"
	"app/internal/i18n"
	"app/internal/tenancy"
	"app/mails"
	"app/models"
	"app/modules/members"
	"app/notifications"
)

const (
	// NotifyQueued tells the agents who are away that a chat waits for any of them.
	NotifyQueued = "support.queued"
	// NotifyMessage tells an agent who is away that their chat has a new message.
	NotifyMessage = "support.message"
	// NotifyReplied tells a tenant's user who is away that the platform replied.
	NotifyReplied = "support.replied"
)

// remindEvery is how often, at most, one side of a chat is reminded of
// messages they missed while away.
const remindEvery = 10 * time.Minute

func visitorKey(id int64) string { return "support:visitor-online:" + strconv.FormatInt(id, 10) }

// markVisitorOnline is markOnline for the person who started chat id: their
// page polls like the desk does.
func markVisitorOnline(ctx context.Context, id int64) error {
	return tenancy.Cache(ctx).Put(ctx, visitorKey(id), true, onlineFor)
}

func remindAfterCommit(tx context.Context, c Conversation, m Message) error {
	return db.AfterCommit(tx, func(ctx context.Context) error {
		if err := remind(ctx, c, m); err != nil {
			laravel.Report(ctx, err)
		}
		return nil
	})
}

// remind tells the side of c that didn't write m about it, when they are
// away and weren't reminded in the last remindEvery: the agent by a notice
// (every agent while the chat waits for one),
// a tenant's user by a notice in their console, a visitor by email if they
// left an address and, a member, on the phones they are signed in on.
func remind(ctx context.Context, c Conversation, m Message) error {
	cache := tenancy.Cache(ctx)
	if m.Sender == FromVisitor {
		if c.AgentID == nil {
			return remindQueue(ctx, c)
		}
		if online, err := cache.Has(ctx, onlineKey(*c.AgentID)); err != nil || online {
			return err
		}
		if due, err := reminderDue(ctx, c.ID, FromAgent); err != nil || !due {
			return err
		}
		return actions.NotifyUser(ctx, *c.AgentID, notifications.Notice{
			Type:  NotifyMessage,
			Title: i18n.Key("New support message"),
			Body:  i18n.Key(":name sent a new message.", "name", c.VisitorName),
			Href:  deskHref(c),
		})
	}
	if c.TenantID == nil && c.RequesterID == nil && c.VisitorEmail == "" {
		return nil
	}
	if online, err := cache.Has(ctx, visitorKey(c.ID)); err != nil || online {
		return err
	}
	if due, err := reminderDue(ctx, c.ID, FromVisitor); err != nil || !due {
		return err
	}
	if c.TenantID != nil {
		return remindTenantUser(ctx, c)
	}
	return tellVisitor(ctx, c, m)
}

// remindQueue tells the agents who are away that c waits for any of them, or
// whoever oversees the desk when Settings name no agent still active.
func remindQueue(ctx context.Context, c Conversation) error {
	if due, err := reminderDue(ctx, c.ID, "queue"); err != nil || !due {
		return err
	}
	all, err := agents(ctx)
	if err != nil {
		return err
	}
	n := notifications.Notice{
		Type:  NotifyQueued,
		Title: i18n.Key("A support chat is waiting"),
		Body:  waitingLine(c),
		Href:  deskHref(c),
	}
	if len(all) == 0 {
		return actions.NotifyUsersWith(ctx, replyPermission(ctx), n)
	}
	var errs []error
	for _, a := range all {
		if !a.Online {
			errs = append(errs, actions.NotifyUser(ctx, a.ID, n))
		}
	}
	return errors.Join(errs...)
}

// waitingLine says who waits in c: only a signed-in member is called one,
// since a visitor may type any name.
func waitingLine(c Conversation) i18n.Text {
	switch {
	case c.TenantID != nil:
		return i18n.Key("Tenant user :name is waiting for a reply.", "name", c.VisitorName)
	case c.RequesterID != nil:
		return i18n.Key("Member :name is waiting for a reply.", "name", c.VisitorName)
	}
	return i18n.Key("Visitor :name is waiting for a reply.", "name", c.VisitorName)
}

func reminderDue(ctx context.Context, id int64, side string) (bool, error) {
	return tenancy.Cache(ctx).Add(ctx, "support:reminded:"+side+":"+strconv.FormatInt(id, 10), true, remindEvery)
}

// remindTenantUser notifies the tenant's user who asked the platform for
// help, in their own console.
func remindTenantUser(ctx context.Context, c Conversation) error {
	tenant, err := model.Query[models.Tenant]().Find(ctx, *c.TenantID)
	if err != nil {
		return err
	}
	inTenant, err := tenancy.Enter(ctx, tenant)
	if err != nil {
		return err
	}
	return actions.NotifyUser(inTenant, *c.RequesterID, notifications.Notice{
		Type:  NotifyReplied,
		Title: i18n.Key("Support replied"),
		Body:  i18n.Key("The support team replied to your question."),
		Href:  "/help",
	})
}

// tellVisitor sends the agent's reply m to c's visitor, in their language,
// with a link back to the chat.
func tellVisitor(ctx context.Context, c Conversation, m Message) error {
	translated, err := translations(ctx, []Message{m}, c.VisitorLanguage)
	if err != nil {
		return err
	}
	text := i18n.Literal(cmp.Or(translated[m.ID], m.Body))
	if m.Body == "" {
		text = i18n.Key("(an image)")
	}
	subject := i18n.Key("You have a new reply from support")
	inTheirs := i18n.WithLocale(ctx, i18n.Parse(c.VisitorLanguage))
	if c.RequesterID != nil {
		if err := members.Push(inTheirs, *c.RequesterID, subject, text, "/support"); err != nil {
			laravel.Report(ctx, err)
		}
	}
	if c.VisitorEmail == "" {
		return nil
	}
	letter := mails.Letter{
		Subject: subject,
		Lines:   []i18n.Text{text},
		Action:  i18n.Key("Open the chat"),
		URL:     tenancy.VisitorURL(ctx, "/support"),
	}
	return mails.SenderFor(ctx).Queue(inTheirs, mail.Addr(c.VisitorEmail), letter)
}
