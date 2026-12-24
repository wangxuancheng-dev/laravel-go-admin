package support

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/rate"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/i18n"
	"app/internal/tenancy"
)

// writer is who may change a message: its side, and the agent among them.
type writer struct {
	senders []string
	userID  *int64
}

var visitorWriter = writer{senders: []string{FromVisitor}}

func agentWriter(id int64) writer {
	return writer{senders: []string{FromAgent, FromNote}, userID: &id}
}

// ownMessage is message id of c that w wrote and hasn't recalled.
func ownMessage(ctx context.Context, c Conversation, id int64, w writer) (Message, error) {
	q := model.Query[Message]().WhereEq("conversation_id", c.ID).WhereIn("sender", w.senders).WhereNull("recalled_at")
	if w.userID != nil {
		q = q.WhereEq("user_id", *w.userID)
	}
	return q.Find(ctx, id)
}

// late reports whether m was sent more than minutes ago.
func late(ctx context.Context, m Message, minutes int) bool {
	return date.Now(ctx).Sub(m.CreatedAt) > time.Duration(minutes)*time.Minute
}

// recall takes back w's message id of c within Settings' recall time: its
// words, translations and file go from the chat, the words (and file name)
// kept among its earlier versions for agents; the message stays as a line
// saying it was recalled. Too late returns an *i18n.Error.
func recall(ctx context.Context, c Conversation, id int64, w writer) error {
	s, err := loadSettings(ctx)
	if err != nil {
		return err
	}
	m, err := ownMessage(ctx, c, id, w)
	switch {
	case err != nil:
		return err
	case s.RecallMinutes == 0:
		return i18n.NewError("Messages can't be recalled.")
	case late(ctx, m, s.RecallMinutes):
		return i18n.NewError("Messages can only be recalled within :minutes minutes.", "minutes", strconv.Itoa(s.RecallMinutes))
	}
	err = db.Transaction(ctx, func(tx context.Context) error {
		if _, err := model.Query[Translation]().WhereEq("message_id", m.ID).Delete(tx); err != nil {
			return err
		}
		// Agents keep what was said, among the earlier versions; the file itself goes.
		said := m.Body
		if m.AttachmentName != nil {
			said = strings.TrimSpace(said + "\n📎 " + *m.AttachmentName)
		}
		if err := model.Create(tx, &MessageEdit{MessageID: m.ID, Body: said}); err != nil {
			return err
		}
		values := db.Values{"body": "", "attachment_path": nil, "attachment_name": nil, "attachment_type": nil, "recalled_at": date.Now(tx)}
		if err := model.Update(tx, &m, values); err != nil {
			return err
		}
		return announce(tx, c.ID)
	})
	if err != nil || m.AttachmentPath == nil {
		return err
	}
	return tenancy.PrivateDisk(ctx).Delete(ctx, *m.AttachmentPath)
}

// changed answers a recall or an edit: back to the chat, with the reason
// when it was refused.
func changed(r *web.Request, err error, back *web.Response) *web.Response {
	var refused *i18n.Error
	if errors.As(err, &refused) {
		i18n.FlashText(r, "error", i18n.TextOf(err))
		return back
	}
	if err != nil {
		return web.Fail(err)
	}
	return back
}

// MessageDestroy recalls the agent's own message or note.
func MessageDestroy(r *web.Request) *web.Response {
	c, stop := findOpen(r)
	if stop != nil {
		return stop
	}
	id, err := r.PathInt("message")
	if err != nil {
		return web.Fail(err)
	}
	return changed(r, recall(r, c, id, agentWriter(authz.User(r).ID)), backTo(r, c))
}

// VisitorMessageDestroy recalls a message of the visitor's open chat.
func VisitorMessageDestroy(r *web.Request) *web.Response {
	c, err := visitorConversation(r)
	if err != nil {
		return web.Fail(err)
	}
	back := web.RedirectRoute("public.support.show")
	if c == nil || c.Status != StatusOpen {
		return back
	}
	id, err := r.PathInt("message")
	if err != nil {
		return web.Fail(err)
	}
	return changed(r, recall(r, *c, id, visitorWriter), back)
}

// HelpMessageDestroy recalls a message of the tenant user's open chat with
// the platform.
func HelpMessageDestroy(r *web.Request) *web.Response {
	who, stop := requesterOf(r)
	if stop != nil {
		return stop
	}
	platform := tenancy.AsPlatform(r)
	open, err := latestHelp(platform, who, true)
	if err != nil {
		return web.Fail(err)
	}
	back := web.RedirectRoute("support.help.show")
	if open == nil {
		return back
	}
	id, err := r.PathInt("message")
	if err != nil {
		return web.Fail(err)
	}
	return changed(r, recall(platform, *open, id, visitorWriter), back)
}

// throttleFiles caps the files one visitor or tenant user (who) sends, on
// top of the route's message limit: a file is far heavier than a line.
func throttleFiles(r *web.Request, form ReplyForm, who string) *web.Response {
	if form.File == nil {
		return nil
	}
	if _, err := rate.Attempt(r, tenancy.Key(r, "support-files:"+who), rate.PerHour(20), rate.PerDay(100)); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(tooMany.On("file", "Too many files sent. Please try again later."))
		}
		return web.Fail(err)
	}
	return nil
}
