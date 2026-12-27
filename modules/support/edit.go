package support

import (
	"context"
	"strconv"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/i18n"
	"app/internal/tenancy"
)

// EditForm is the new words for a message its writer sent.
type EditForm struct {
	Body string `json:"body"`
}

func (f *EditForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Body, rule.Required, rule.Max(2000)))
}

// editMessage puts body in place of the words of w's message id in c within
// Settings' edit time, marking it edited and translating it again. Too late
// returns an *i18n.Error.
func editMessage(ctx context.Context, c Conversation, id int64, w writer, body string) error {
	s, err := loadSettings(ctx)
	if err != nil {
		return err
	}
	m, err := ownMessage(ctx, c, id, w)
	switch {
	case err != nil:
		return err
	case s.EditMinutes == 0:
		return i18n.NewError("Messages can't be edited.")
	case late(ctx, m, s.EditMinutes):
		return i18n.NewError("Messages can only be edited within :minutes minutes.", "minutes", strconv.Itoa(s.EditMinutes))
	}
	return db.Transaction(ctx, func(tx context.Context) error {
		// The visitor was reading this reply translated, so its new words are too.
		had, err := translations(tx, []Message{m}, c.VisitorLanguage)
		if err != nil {
			return err
		}
		if _, err := model.Query[Translation]().WhereEq("message_id", m.ID).Delete(tx); err != nil {
			return err
		}
		if err := model.Create(tx, &MessageEdit{MessageID: m.ID, Body: m.Body}); err != nil {
			return err
		}
		if err := model.Update(tx, &m, db.Values{"body": body, "edited_at": date.Now(tx)}); err != nil {
			return err
		}
		m.Body = body
		if err := announce(tx, c.ID); err != nil {
			return err
		}
		if m.Sender == FromAgent && had[m.ID] != "" {
			return translateAfterCommit(tx, Translate{MessageID: m.ID, Language: c.VisitorLanguage})
		}
		return translateLater(tx, c, m)
	})
}

// MessageEditIndex is the words a message of the chat had before each edit,
// oldest first, for agents to see what was first said.
func MessageEditIndex(r *web.Request) *web.Response {
	c, err := model.Query[Conversation]().FromRoute(r, "conversation")
	if err != nil {
		return web.Fail(err)
	}
	id, err := r.PathInt("message")
	if err != nil {
		return web.Fail(err)
	}
	m, err := model.Query[Message]().WhereEq("conversation_id", c.ID).Find(r, id)
	if err != nil {
		return web.Fail(err)
	}
	edits, err := model.Query[MessageEdit]().WhereEq("message_id", m.ID).OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"edits": edits})
}

// MessageUpdate changes the words of the agent's own message or note.
func MessageUpdate(r *web.Request) *web.Response {
	form, err := r.Validate[EditForm]()
	if err != nil {
		return web.Fail(err)
	}
	c, stop := findOpen(r)
	if stop != nil {
		return stop
	}
	id, err := r.PathInt("message")
	if err != nil {
		return web.Fail(err)
	}
	return changed(r, editMessage(r, c, id, agentWriter(authz.User(r).ID), form.Body), backTo(r, c))
}

// VisitorMessageUpdate changes the words of a message of the visitor's open
// chat.
func VisitorMessageUpdate(r *web.Request) *web.Response {
	form, err := r.Validate[EditForm]()
	if err != nil {
		return web.Fail(err)
	}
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
	return changed(r, editMessage(r, *c, id, visitorWriter, form.Body), back)
}

// HelpMessageUpdate changes the words of a message of the tenant user's open
// chat with the platform.
func HelpMessageUpdate(r *web.Request) *web.Response {
	form, err := r.Validate[EditForm]()
	if err != nil {
		return web.Fail(err)
	}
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
	return changed(r, editMessage(platform, *open, id, visitorWriter, form.Body), back)
}
