package support

import (
	"context"
	"errors"
	"strconv"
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

// lateToChange reports whether m is past the time Settings gives its writer
// to recall or edit it, and that time in minutes ("0" turning both off).
func lateToChange(ctx context.Context, m Message) (late bool, minutes string, err error) {
	s, err := loadSettings(ctx)
	if err != nil {
		return false, "", err
	}
	return date.Now(ctx).Sub(m.CreatedAt) > time.Duration(s.RecallMinutes)*time.Minute, strconv.Itoa(s.RecallMinutes), nil
}

// recall takes back message id of c, found among senders (and userID's
// when given), within Settings' recall time: its words, translations and
// file go; the message stays as a line saying it was recalled. Too late
// returns an *i18n.Error.
func recall(ctx context.Context, c Conversation, id int64, senders []string, userID *int64) error {
	q := model.Query[Message]().WhereEq("conversation_id", c.ID).WhereIn("sender", senders).WhereNull("recalled_at")
	if userID != nil {
		q = q.WhereEq("user_id", *userID)
	}
	m, err := q.Find(ctx, id)
	if err != nil {
		return err
	}
	late, minutes, err := lateToChange(ctx, m)
	switch {
	case err != nil:
		return err
	case minutes == "0":
		return i18n.NewError("Messages can't be recalled.")
	case late:
		return i18n.NewError("Messages can only be recalled within :minutes minutes.", "minutes", minutes)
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
	me := authz.User(r).ID
	return changed(r, recall(r, c, id, []string{FromAgent, FromNote}, &me), backTo(r, c))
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
	return changed(r, recall(r, *c, id, []string{FromVisitor}, nil), back)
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
	return changed(r, recall(platform, *open, id, []string{FromVisitor}, nil), back)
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
