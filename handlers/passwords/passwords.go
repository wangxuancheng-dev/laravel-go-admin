package passwords

import (
	"errors"
	"strings"

	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/internal/i18n"
	"app/internal/loginsec"
	"app/internal/module"
	"app/internal/pwned"
	"app/internal/tenancy"
)

type ForgotPassword struct {
	Email string `json:"email" transform:"lowercase"`
}

func (f *ForgotPassword) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Email, rule.Required, rule.Email))
}

type NewPassword struct {
	Token                string `json:"token"`
	Email                string `json:"email" transform:"lowercase"`
	Password             string `json:"password"`
	PasswordConfirmation string `json:"password_confirmation"`
}

func (f *NewPassword) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Token, rule.Required),
		rule.Field(&f.Email, rule.Required, rule.Email),
		rule.Field(&f.Password, rule.Required, rule.Password, loginsec.MinLength, pwned.NotBreached, hash.Password, rule.Confirmed),
	)
}

func ShowForgotPassword(r *web.Request) *web.Response {
	sections, err := module.Sections(r, tenancy.ScopeOf(r), "forgot-password")
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("auth/ForgotPassword", inertia.Props{"sections": sections})
}

func SendResetLink(r *web.Request) *web.Response {
	form, err := r.Validate[ForgotPassword]()
	if err != nil {
		return web.Fail(err)
	}
	if res := throttleReset(r, form.Email); res != nil {
		return res
	}
	if err := actions.SendPasswordResetLink(r, form.Email); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "members.reset_sent")
	return web.Back()
}

func ShowResetPassword(r *web.Request) *web.Response {
	return inertia.Render("auth/ResetPassword", inertia.Props{
		"token": r.PathValue("token"),
		"email": r.URL.Query().Get("email"),
	})
}

func ResetPassword(r *web.Request) *web.Response {
	form, err := r.Validate[NewPassword]()
	if err != nil {
		return web.Fail(err)
	}
	if res := throttleReset(r, form.Email); res != nil {
		return res
	}
	user, err := actions.ResetPassword(r, form.Email, form.Token, form.Password)
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.RevokeSessions(r, user); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "members.password_reset")
	return web.RedirectRoute("login")
}

// APISendResetLink is the JSON equivalent of SendResetLink.
func APISendResetLink(r *web.Request) *web.Response {
	form, err := r.Validate[ForgotPassword]()
	if err != nil {
		return web.Fail(err)
	}
	if res := throttleReset(r, form.Email); res != nil {
		return res
	}
	if err := actions.SendPasswordResetLink(r, form.Email); err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]string{
		"status": i18n.T(r, "members.reset_sent"),
	})
}

// APIResetPassword is the JSON equivalent of ResetPassword.
func APIResetPassword(r *web.Request) *web.Response {
	form, err := r.Validate[NewPassword]()
	if err != nil {
		return web.Fail(err)
	}
	if res := throttleReset(r, form.Email); res != nil {
		return res
	}
	user, err := actions.ResetPassword(r, form.Email, form.Token, form.Password)
	if err != nil {
		return web.Fail(err)
	}
	// API routes usually have no session; RevokeSessions still clears the
	// remember-me token. ResetPassword already revoked bearer credentials.
	if err := actions.RevokeSessions(r, user); err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]string{"status": i18n.T(r, "members.password_reset")})
}

func throttleReset(r *web.Request, email string) *web.Response {
	limit := rate.PerMinute(5)
	key := tenancy.Key(r, "password-reset:"+strings.ToLower(email)+"|"+r.IP())
	if _, err := rate.Attempt(r, key, limit); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return i18n.Fail(r, tooMany.On("email", i18n.Msg("members.reset_throttled")))
		}
		return web.Fail(err)
	}
	return nil
}
