package support

import (
	"context"
	"errors"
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

// recallWindow is how long after sending a message its writer may take it back.
const recallWindow = 2 * time.Minute

var errRecallTooLate = i18n.NewError("Messages can only be recalled within 2 minutes.")

// recall takes back message id of c, found among senders (and userID's
// when given): its words, translations and file go; the message stays as a
// line saying it was recalled.
func recall(ctx context.Context, c Conversation, id int64, senders []string, userID *int64) error {
	q := model.Query[Message]().WhereEq("conversation_id", c.ID).WhereIn("sender", senders).WhereNull("recalled_at")
	if userID != nil {
		q = q.WhereEq("user_id", *userID)
	}
	m, err := q.Find(ctx, id)
	if err != nil {
		return err
	}
	if date.Now(ctx).Sub(m.CreatedAt) > recallWindow {
		return errRecallTooLate
	}
	err = db.Transaction(ctx, func(tx context.Context) error {
		if _, err := model.Query[Translation]().WhereEq("message_id", m.ID).Delete(tx); err != nil {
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

// recalled answers a recall: back to the chat, with the reason when it was
// too late.
func recalled(r *web.Request, err error, back *web.Response) *web.Response {
	if errors.Is(err, errRecallTooLate) {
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
	me := authz.User(r).ID
	return recalled(r, recall(r, c, id, []string{FromAgent, FromNote}, &me), backTo(r, c))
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
	return recalled(r, recall(r, *c, id, []string{FromVisitor}, nil), back)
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
	return recalled(r, recall(platform, *open, id, []string{FromVisitor}, nil), back)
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
