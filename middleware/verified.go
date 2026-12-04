package middleware

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/web"

	"app/authz"
	"app/models"
)

// RequireVerifiedEmail blocks unverified interactive users from the console and
// API. Service accounts (API clients with no user) are exempt.
type RequireVerifiedEmail struct{}

func (RequireVerifiedEmail) Handle(r *web.Request, next web.Next) *web.Response {
	if authz.IsService(r) {
		return next(r)
	}
	user := models.CurrentUser(r)
	if user == nil {
		return next(r)
	}
	if user.EmailVerifiedAt != nil {
		return next(r)
	}
	return auth.RequireVerifiedEmail{}.Handle(r, next)
}

// RequireVerifiedAPI rejects personal API actors whose email is unverified.
// Prefer this after auth.Via so JSON clients get a stable 403.
type RequireVerifiedAPI struct{}

func (RequireVerifiedAPI) Handle(r *web.Request, next web.Next) *web.Response {
	if authz.IsService(r) {
		return next(r)
	}
	user := models.CurrentUser(r)
	if user == nil || user.EmailVerifiedAt != nil {
		return next(r)
	}
	return web.JSON(map[string]string{
		"message": "Your email address is not verified.",
	}).WithStatus(http.StatusForbidden)
}
