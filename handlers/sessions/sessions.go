package sessions

import (
	"errors"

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
		return i18n.InvalidText(r, "captcha_token", i18n.TextOf(err))
	}

	throttle := loginsec.Throttle{Prefix: "login", Email: form.Email, IP: r.IPNetwork()}
	if err := throttle.Check(r); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(tooMany.On("email", "Too many login attempts. Please try again later."))
		}
		return web.Fail(err)
	}

	// The framework's own counter is shared by every tenant; throttle above is the one that applies.
	if err := auth.AttemptThrottled(r, form.Email, form.Password, form.Remember, rate.PerSecond(1_000_000)); err != nil {
		throttle.Failed(r)
		seclog.FromRequest(r, models.SecLoginFailed, nil, form.Email, map[string]any{"reason": "credentials"})
		return web.Fail(err)
	}

	throttle.Succeeded(r)

	if user := models.CurrentUser(r); user != nil && user.HasTwoFactor() {
		id := user.ID
		remember := form.Remember
		// Logging out empties the session; keep the page they were headed for.
		intended := r.Session().Get(loginsec.IntendedKey)
		_ = auth.LogoutCurrentDevice(r)
		if intended != nil {
			r.Session().Put(loginsec.IntendedKey, intended)
		}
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

// Again signs out a user due to sign in again and sends them back to the page
// they were on, which leads a guest through the login page and back. Someone
// who signed in again in another tab just gets their page.
func Again(r *web.Request) *web.Response {
	if user := models.CurrentUser(r); user != nil && actions.SignInAged(r) {
		seclog.FromRequest(r, models.SecLogout, &user.ID, user.Email, map[string]any{"via": "sign_in_again"})
		actions.EndCurrentDevice(r)
		if err := auth.LogoutCurrentDevice(r); err != nil {
			return web.Fail(err)
		}
		inertia.ClearHistory(r)
	}
	return web.Back()
}

func Destroy(r *web.Request) *web.Response {
	if user := models.CurrentUser(r); user != nil {
		seclog.FromRequest(r, models.SecLogout, &user.ID, user.Email, nil)
	}
	actions.EndCurrentDevice(r)
	if err := auth.LogoutCurrentDevice(r); err != nil {
		return web.Fail(err)
	}

	inertia.ClearHistory(r)

	return web.RedirectRoute("login").WithoutCookie("remember_web")
}
