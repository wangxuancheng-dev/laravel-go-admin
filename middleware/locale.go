package middleware

import (
	laravel "go.laravel.com"
	"go.laravel.com/web"

	"app/actions"
	"app/authz"
	"app/internal/i18n"
)

// Locale stores the visitor's language on the request context for i18n.T.
type Locale struct{}

func (Locale) Handle(r *web.Request, next web.Next) *web.Response {
	return next(r.WithContext(i18n.WithLocale(r.Context(), i18n.Detect(r))))
}

// RememberLocale makes a signed-in user's saved language win over this
// browser's cookie, so a language picked on one device follows them to the
// next. A user with none saved yet gets the one they're reading now, which is
// also what mail sent later from a job uses. An impersonated session is left
// alone: the operator's language isn't the user's.
type RememberLocale struct{}

func (RememberLocale) Handle(r *web.Request, next web.Next) *web.Response {
	user := authz.User(r)
	if user == nil || user.ID == 0 || r.Session().Get("impersonating") != nil {
		return next(r)
	}
	if user.Locale != nil {
		return next(r.WithContext(i18n.WithLocale(r.Context(), i18n.Parse(*user.Locale))))
	}
	if err := actions.RememberLocale(r, *user, i18n.LocaleOf(r)); err != nil {
		laravel.Report(r, err)
	}
	return next(r)
}
