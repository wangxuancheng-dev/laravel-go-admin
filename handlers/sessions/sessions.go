package sessions

import (
	"errors"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/tenancy"
)

func Create(r *web.Request) *web.Response {
	return inertia.Render("auth/Login", nil)
}

type Login struct {
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
	Remember bool   `json:"remember"`
	Website  string `json:"website"` // honeypot for bots
}

func (f *Login) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email),
		rule.Field(&f.Password, rule.Required),
		rule.Field(&f.Website, rule.Max(0)),
	)
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Login]()
	if err != nil {
		return web.Fail(err)
	}
	if form.Website != "" {
		return web.RedirectRoute(authz.HomeRoute(r))
	}

	limit := rate.PerMinute(5)
	key := tenancy.Key(r, "login:"+strings.ToLower(form.Email)+"|"+r.IP())

	if _, err := rate.Check(r, key, limit); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(tooMany.On("email", "Too many login attempts. Please try again later."))
		}
		return web.Fail(err)
	}

	if err := auth.Attempt(r, form.Email, form.Password, form.Remember); err != nil {
		_ = rate.Hit(r, key, limit)
		return web.Fail(err)
	}

	_ = rate.Clear(r, key)
	tenancy.BindSession(r)

	return auth.RedirectIntendedRoute(authz.HomeRoute(r))
}

func Destroy(r *web.Request) *web.Response {
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}

	inertia.ClearHistory(r)

	return web.RedirectRoute("login")
}
