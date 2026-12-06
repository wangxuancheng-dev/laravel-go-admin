package verification

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/authz"
	"app/mails"
	"app/models"
)

func Notice(r *web.Request) *web.Response {
	user := authz.User(r)
	if user != nil && user.EmailVerifiedAt != nil {
		return web.RedirectRoute(authz.HomeRoute(r))
	}
	return inertia.Render("auth/VerifyEmail", nil)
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
	inertia.Flash(r, "status", "A new verification link has been sent.")
	return web.Back()
}

func Verify(r *web.Request) *web.Response {
	if _, err := auth.VerifyEmail[models.User](r); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "status", "Your email address has been verified.")
	return auth.RedirectIntendedRoute(authz.HomeRoute(r))
}
