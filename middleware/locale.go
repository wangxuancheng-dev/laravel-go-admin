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

// RememberLocale records the language a signed-in user reads the console in,
// so mail and group posts sent later from a job use it. An impersonated
// session is skipped: the operator's language isn't the user's.
type RememberLocale struct{}

func (RememberLocale) Handle(r *web.Request, next web.Next) *web.Response {
	user := authz.User(r)
	if user != nil && user.ID != 0 && r.Session().Get("impersonating") == nil {
		if err := actions.RememberLocale(r, *user, i18n.LocaleOf(r)); err != nil {
			laravel.Report(r, err)
		}
	}
	return next(r)
}
