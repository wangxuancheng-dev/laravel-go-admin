package registrations

import (
	"os"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/authz"
	"app/internal/captcha"
	"app/internal/module"
	"app/internal/softdelete"
	"app/internal/tenancy"
	"app/models"
)

type SignUp struct {
	Name                 string `json:"name"`
	Email                string `json:"email" transform:"lowercase"`
	Password             string `json:"password"`
	PasswordConfirmation string `json:"password_confirmation"`
	Website              string `json:"website"` // honeypot
	Invite               string `json:"invite"`
	CaptchaToken         string `json:"captcha_token"`
}

func (f *SignUp) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(100)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(150), softdelete.Unique[models.User]()),
		rule.Field(&f.Password, rule.Required, rule.Password, hash.Password, rule.Confirmed),
		rule.Field(&f.Website, rule.Max(0)),
		rule.Field(&f.CaptchaToken, rule.Max(2048)),
	)
}

func Create(r *web.Request) *web.Response {
	if !registrationOpen(r) {
		return web.Abort(404)
	}
	cfg := captcha.FromEnv()
	return inertia.Render("auth/Register", inertia.Props{
		"invite":           r.URL.Query().Get("invite"),
		"captcha_driver":   cfg.Driver,
		"captcha_site_key": cfg.SiteKey,
		"captcha_enabled":  cfg.Enabled(),
	})
}

func Store(r *web.Request) *web.Response {
	if !registrationOpen(r) {
		return web.Abort(404)
	}
	form, err := r.Validate[SignUp]()
	if err != nil {
		return web.Fail(err)
	}
	if form.Website != "" {
		return web.RedirectRoute("login")
	}
	if err := captcha.Verify(r, captcha.FromEnv(), form.CaptchaToken, r.IP()); err != nil {
		return web.Invalid("captcha_token", err.Error())
	}
	if tenancy.Enabled(r) && tenancy.ScopeOf(r) == module.Tenant {
		if ok, err := consumeInvite(r, form.Invite); err != nil {
			return web.Fail(err)
		} else if !ok && envTrue("AUTH_REGISTER_REQUIRE_INVITE") {
			return web.Invalid("invite", "A valid invite is required.")
		}
	}

	user, err := actions.CreateUser(r, actions.UserInput{
		Name: form.Name, Email: form.Email, Password: form.Password, SkipVerify: true,
	})
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Login(r, &user, false); err != nil {
		return web.Fail(err)
	}
	tenancy.BindSession(r)
	_ = auth.SendVerificationLink(r, &user)
	r.Session().Flash("status", "Account created. Please verify your email.")
	return web.RedirectRoute(authz.HomeRoute(r))
}

func registrationOpen(r *web.Request) bool {
	if !envTrue("AUTH_REGISTER") {
		return false
	}
	if tenancy.Enabled(r) && tenancy.ScopeOf(r) == module.Platform {
		return false
	}
	return true
}

func envTrue(key string) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	return v == "1" || v == "true" || v == "yes"
}
