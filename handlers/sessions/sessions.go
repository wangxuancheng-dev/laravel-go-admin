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

	"app/actions"
	"app/authz"
	"app/handlers/sociallogin"
	"app/handlers/twofactor"
	"app/internal/captcha"
	"app/internal/i18n"
	"app/internal/loginsec"
	"app/internal/module"
	"app/internal/tenancy"
	"app/models"
	"app/seclog"
	"app/services"
)

func Create(r *web.Request) *web.Response {
	props := inertia.Props(captcha.PageProps(r, services.From(r).Captcha()))
	providers, labels := sociallogin.ProvidersWithLabels(r)
	props["social_providers"] = providers
	if len(labels) > 0 {
		props["social_provider_labels"] = labels
	}
	sections, err := module.Sections(r, tenancy.ScopeOf(r), "login")
	if err != nil {
		return web.Fail(err)
	}
	props["sections"] = sections
	return inertia.Render("auth/Login", props)
}

type Login struct {
	Email        string `json:"email" transform:"lowercase"`
	Password     string `json:"password"`
	Remember     bool   `json:"remember"`
	Website      string `json:"website"` // honeypot for bots
	CaptchaToken string `json:"captcha_token"`
}

func (f *Login) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email),
		rule.Field(&f.Password, rule.Required),
		rule.Field(&f.Website, rule.Max(0)),
		rule.Field(&f.CaptchaToken, rule.Max(2048)),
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
	if err := captcha.Verify(r, services.From(r).Captcha(), form.CaptchaToken, r.IP()); err != nil {
		seclog.FromRequest(r, models.SecLoginFailed, nil, form.Email, map[string]any{"reason": "captcha"})
		return i18n.Invalid(r, "captcha_token", captchaKey(err))
	}

	limit := loginsec.LoginLimit(r)
	key := tenancy.Key(r, "login:"+strings.ToLower(form.Email)+"|"+r.IP())

	if _, err := rate.Check(r, key, limit); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return i18n.Fail(r, tooMany.On("email", i18n.Msg("auth.login_throttled")))
		}
		return web.Fail(err)
	}

	if err := auth.Attempt(r, form.Email, form.Password, form.Remember); err != nil {
		_ = rate.Hit(r, key, limit)
		seclog.FromRequest(r, models.SecLoginFailed, nil, form.Email, map[string]any{"reason": "credentials"})
		return i18n.Fail(r, err)
	}

	_ = rate.Clear(r, key)

	if user := models.CurrentUser(r); user != nil && user.HasTwoFactor() {
		id := user.ID
		remember := form.Remember
		_ = auth.Logout(r)
		twofactor.StartChallenge(r, id, remember)
		seclog.FromRequest(r, models.SecTwoFactorChallenge, &id, form.Email, nil)
		return web.RedirectRoute("two-factor.challenge")
	}

	if user := models.CurrentUser(r); user != nil {
		seclog.FromRequest(r, models.SecLoginSuccess, &user.ID, user.Email, nil)
	}
	tenancy.BindSession(r)
	actions.StampSession(r)
	return auth.RedirectIntendedRoute(authz.HomeRoute(r))
}

func captchaKey(err error) string {
	if errors.Is(err, captcha.ErrUnavailable) {
		return "auth.captcha_unavailable"
	}
	return "auth.captcha_failed"
}

func Destroy(r *web.Request) *web.Response {
	if user := models.CurrentUser(r); user != nil {
		seclog.FromRequest(r, models.SecLogout, &user.ID, user.Email, nil)
	}
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}

	inertia.ClearHistory(r)

	return web.RedirectRoute("login")
}
