package members

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/i18n"
)

var onClose []func(ctx context.Context, m Member) error

// OnClose adds what a module erases about a member who deletes their own
// account. It runs in the transaction that deletes them; call it from init.
func OnClose(erase func(ctx context.Context, m Member) error) {
	onClose = append(onClose, erase)
}

// closeAccount deletes a member at their own request, with what other modules
// keep about them. Their orders stay, as records of money, under an id that
// names nobody any more.
func closeAccount(ctx context.Context, m *Member) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		for _, erase := range onClose {
			if err := erase(ctx, *m); err != nil {
				return err
			}
		}
		return model.Delete(ctx, m)
	})
}

// CloseForm confirms deleting the account with the password, when there is one.
type CloseForm struct {
	CurrentPassword string `json:"current_password"`
	hasPassword     bool
}

func (f *CloseForm) Rules() validation.Rules {
	if !f.hasPassword {
		return validation.For(f)
	}
	return validation.For(f, rule.Field(&f.CurrentPassword, rule.Required.Message("Current password is required.")))
}

// closeCurrent deletes the signed-in member once they confirm their password,
// if they have one, for the web form and the app API alike.
func closeCurrent(r *web.Request) *web.Response {
	m := Current(r)
	form := &CloseForm{hasPassword: m.Password != ""}
	if err := r.ValidateInto(form); err != nil {
		return web.Fail(err)
	}
	if m.Password != "" && !hash.Check(form.CurrentPassword, m.Password) {
		return i18n.Invalid(r, "current_password", "The current password is incorrect.")
	}
	if err := closeAccount(r, m); err != nil {
		return web.Fail(err)
	}
	return nil
}

// AccountDestroy deletes the member's account. Unverified members may too.
func AccountDestroy(r *web.Request) *web.Response {
	if res := closeCurrent(r); res != nil {
		return res
	}
	Logout(r)
	i18n.Flash(r, "status", "Your account has been deleted.")
	return web.RedirectRoute("public.members.login")
}

func AppMeDestroy(r *web.Request) *web.Response {
	if res := closeCurrent(r); res != nil {
		return res
	}
	return web.NoContent()
}
