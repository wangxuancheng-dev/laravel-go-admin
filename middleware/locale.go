package middleware

import (
	laravel "go.laravel.com"
	"go.laravel.com/web"

	"app/actions"
	"app/authz"
	"app/internal/i18n"
	"app/internal/tenancy"
	"app/modules/settings"
)

// Locale stores the visitor's language on the request context for lang.Get.
type Locale struct {
	// Workspace answers a request that asks for no language, as search
	// engines' do, in the workspace's default one.
	Workspace bool
}

func (m Locale) Handle(r *web.Request, next web.Next) *web.Response {
	locale := i18n.Detect(r)
	if _, err := r.Cookie(i18n.CookieName); m.Workspace && err != nil && r.Header.Get("Accept-Language") == "" {
		locale = settings.DefaultLocale(r)
	}
	return next(r.WithContext(i18n.WithLocale(r.Context(), locale)))
}

// UserLocale, in the consoles, makes a signed-in user's saved language win over this
// browser's cookie, so a language picked on one device follows them to the
// next. For a user with none saved yet it saves the one they're reading now,
// which mail sent later from a job is written in. An impersonated session is
// left alone: the operator's language isn't the user's.
type UserLocale struct{}

func (UserLocale) Handle(r *web.Request, next web.Next) *web.Response {
	user := authz.User(r)
	if !tenancy.InConsole(r) || user == nil || user.ID == 0 || r.Session().Get("impersonating") != nil {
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
