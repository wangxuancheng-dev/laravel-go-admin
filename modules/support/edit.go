package support

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/i18n"
)

// EditForm is an agent's new words for a message they sent.
type EditForm struct {
	Body string `json:"body"`
}

func (f *EditForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Body, rule.Required, rule.Max(2000)))
}

// editMessage puts body in place of the words of userID's message or note
// id in c, marking it edited and translating it again, within the time
// Settings gives for recalling. Too late returns an *i18n.Error.
func editMessage(ctx context.Context, c Conversation, id, userID int64, body string) error {
	m, err := model.Query[Message]().WhereEq("conversation_id", c.ID).WhereIn("sender", []string{FromAgent, FromNote}).
		WhereEq("user_id", userID).WhereNull("recalled_at").Find(ctx, id)
	if err != nil {
		return err
	}
	late, minutes, err := lateToChange(ctx, m)
	switch {
	case err != nil:
		return err
	case minutes == "0":
		return i18n.NewError("Messages can't be edited.")
	case late:
		return i18n.NewError("Messages can only be edited within :minutes minutes.", "minutes", minutes)
	}
	return db.Transaction(ctx, func(tx context.Context) error {
		if _, err := model.Query[Translation]().WhereEq("message_id", m.ID).Delete(tx); err != nil {
			return err
		}
		if err := model.Update(tx, &m, db.Values{"body": body, "edited_at": date.Now(tx)}); err != nil {
			return err
		}
		m.Body = body
		if err := announce(tx, c.ID); err != nil {
			return err
		}
		return translateLater(tx, c, m)
	})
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
	return changed(r, editMessage(r, c, id, authz.User(r).ID, form.Body), backTo(r, c))
}
