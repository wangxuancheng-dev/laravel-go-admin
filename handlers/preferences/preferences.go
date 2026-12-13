// Package preferences saves how the console looks to the signed-in user: the
// language, theme, accent colour and timezone picked in the header switchers.
package preferences

import (
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/clocktz"
	"app/internal/i18n"
	"app/modules/settings"
)

// Neutral is the accent a user picks to keep the console black and white in a
// workspace that has a brand colour; null follows the workspace instead.
const Neutral = "neutral"

// Form holds the switchers' values; each one sends only its own field, and
// null puts that preference back to the default.
type Form struct {
	Locale   validation.Sometimes[string]  `json:"locale"`
	Theme    validation.Sometimes[*string] `json:"theme"`
	Accent   validation.Sometimes[*string] `json:"accent"`
	Timezone validation.Sometimes[*string] `json:"timezone"`
}

func (f *Form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Locale, rule.Required, rule.In(i18n.Codes()...)),
		rule.Field(&f.Theme, rule.In("light", "dark", "system")),
		rule.Field(&f.Accent, rule.In(append([]string{Neutral}, settings.BrandColors...)...)),
		rule.Field(&f.Timezone, rule.In(clocktz.Names()...)),
	)
}

func Update(r *web.Request) *web.Response {
	user := authz.User(r)
	if user == nil {
		return web.Fail(auth.ErrUnauthenticated)
	}
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}
	values := db.Values{
		"locale":   form.Locale,
		"theme":    form.Theme,
		"accent":   form.Accent,
		"timezone": form.Timezone,
	}
	if err := model.Update(r, user, values); err != nil {
		return web.Fail(err)
	}
	return web.NoContent()
}
