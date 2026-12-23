package verification

import (
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/authz"
	"app/internal/i18n"
	"app/mails"
	"app/models"
)

func Notice(r *web.Request) *web.Response {
	user := authz.User(r)
	if user == nil {
		return web.Fail(auth.ErrUnauthenticated)
	}
	if user.EmailVerifiedAt != nil {
		return web.RedirectRoute(authz.HomeRoute(r))
	}
	return inertia.Render("auth/VerifyEmail", inertia.Props{"email": user.Email})
}

func Resend(r *web.Request) *web.Response {
	user := authz.User(r)
	if user == nil {
		return web.Fail(auth.ErrUnauthenticated)
	}
	if user.EmailVerifiedAt != nil {
		return web.RedirectRoute(authz.HomeRoute(r))
	}
	if err := mails.SendVerificationLink(r, user); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "A new verification link has been sent.")
	return web.Back()
}

type UpdateForm struct {
	Email           string `json:"email" transform:"lowercase"`
	CurrentPassword string `json:"current_password"`
	userID          int64
}

func (f *UpdateForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(150), actions.EmailUnique(f.userID)),
		rule.Field(&f.CurrentPassword, rule.Required, rule.Max(255)),
	)
}

func Update(r *web.Request) *web.Response {
	user := authz.User(r)
	if user == nil {
		return web.Fail(auth.ErrUnauthenticated)
	}
	if user.EmailVerifiedAt != nil {
		return web.RedirectRoute(authz.HomeRoute(r))
	}
	form := UpdateForm{userID: user.ID}
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}
	if !hash.Check(form.CurrentPassword, user.Password) {
		return i18n.Invalid(r, "current_password", "The current password is incorrect.")
	}
	if err := model.Update(r, user, db.Values{"email": form.Email, "email_verified_at": nil}); err != nil {
		return web.Fail(err)
	}
	user.Email = form.Email
	if err := mails.SendVerificationLink(r, user); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "Email updated. A new verification link has been sent.")
	return web.Back()
}

func Verify(r *web.Request) *web.Response {
	if _, err := auth.VerifyEmail[models.User](r); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "Your email address has been verified.")
	return auth.RedirectIntendedRoute(authz.HomeRoute(r))
}
