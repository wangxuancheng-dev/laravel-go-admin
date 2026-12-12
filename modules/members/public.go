package members

import (
	"errors"
	"strings"

	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/captcha"
	"app/internal/loginsec"
	"app/internal/pwned"
	"app/internal/tenancy"
	"app/models"
	"app/modules/orders"
	"app/seclog"
	"app/services"
)

func LoginCreate(r *web.Request) *web.Response {
	props := inertia.Props(captcha.PageProps(r, services.From(r).Captcha()))
	return inertia.Render("public/members/Login", props)
}

type loginForm struct {
	Email        string `json:"email" transform:"lowercase"`
	Password     string `json:"password"`
	Website      string `json:"website"`
	CaptchaToken string `json:"captcha_token"`
}

func (f *loginForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email),
		rule.Field(&f.Password, rule.Required),
		rule.Field(&f.Website, rule.Max(0)),
		rule.Field(&f.CaptchaToken, rule.Max(2048)),
	)
}

func LoginStore(r *web.Request) *web.Response {
	form, err := r.Validate[loginForm]()
	if err != nil {
		return web.Fail(err)
	}
	if form.Website != "" {
		return web.RedirectRoute("public.members.login")
	}
	if err := captcha.Verify(r, services.From(r).Captcha(), form.CaptchaToken, r.IP()); err != nil {
		seclog.FromRequest(r, models.SecLoginFailed, nil, form.Email, map[string]any{"reason": "captcha", "via": "member"})
		return web.Invalid("captcha_token", err.Error())
	}

	limit := loginsec.LoginLimit(r)
	key := tenancy.Key(r, "member-login:"+strings.ToLower(form.Email)+"|"+r.IP())
	if _, err := rate.Check(r, key, limit); err != nil {
		if over, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(over.On("email", "Too many login attempts. Please try again later."))
		}
		return web.Fail(err)
	}

	member, err := findForLogin(r, form.Email)
	if err != nil {
		return web.Fail(err)
	}
	if member == nil || !hash.Check(form.Password, member.Password) {
		_ = rate.Hit(r, key, limit)
		seclog.FromRequest(r, models.SecLoginFailed, nil, form.Email, map[string]any{"reason": "credentials", "via": "member"})
		return web.Invalid("email", "These credentials do not match our records.")
	}
	_ = rate.Clear(r, key)

	Login(r, member)
	seclog.FromRequest(r, models.SecLoginSuccess, nil, member.Email, map[string]any{"via": "member", "member_id": member.ID})
	inertia.Flash(r, "status", "Signed in.")
	return web.RedirectRoute(memberHome(member))
}

func LogoutStore(r *web.Request) *web.Response {
	Logout(r)
	inertia.Flash(r, "status", "Signed out.")
	return web.RedirectRoute("public.members.login")
}

func AccountShow(r *web.Request) *web.Response {
	m := Current(r)
	purchases, err := orders.ForMember(r, m.ID, 50)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("public/members/Account", inertia.Props{
		"member": map[string]any{
			"id": m.ID, "name": m.Name, "email": m.Email, "phone": m.Phone,
		},
		"orders": purchases,
	})
}

func ForgotCreate(r *web.Request) *web.Response {
	props := inertia.Props(captcha.PageProps(r, services.From(r).Captcha()))
	return inertia.Render("public/members/ForgotPassword", props)
}

type forgotForm struct {
	Email        string `json:"email" transform:"lowercase"`
	Website      string `json:"website"`
	CaptchaToken string `json:"captcha_token"`
}

func (f *forgotForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email),
		rule.Field(&f.Website, rule.Max(0)),
		rule.Field(&f.CaptchaToken, rule.Max(2048)),
	)
}

func ForgotStore(r *web.Request) *web.Response {
	form, err := r.Validate[forgotForm]()
	if err != nil {
		return web.Fail(err)
	}
	if form.Website != "" {
		return web.RedirectRoute("public.members.login")
	}
	if err := captcha.Verify(r, services.From(r).Captcha(), form.CaptchaToken, r.IP()); err != nil {
		return web.Invalid("captcha_token", err.Error())
	}
	if res := throttleMemberReset(r, form.Email); res != nil {
		return res
	}
	if err := SendPasswordResetLink(r, form.Email); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "status", "If that email has an account, we've sent it a reset link.")
	return web.RedirectRoute("public.members.login")
}

func ResetCreate(r *web.Request) *web.Response {
	return inertia.Render("public/members/ResetPassword", inertia.Props{
		"token": r.PathValue("token"),
		"email": r.URL.Query().Get("email"),
	})
}

type resetForm struct {
	Token                string `json:"token"`
	Email                string `json:"email" transform:"lowercase"`
	Password             string `json:"password"`
	PasswordConfirmation string `json:"password_confirmation"`
}

func (f *resetForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Token, rule.Required),
		rule.Field(&f.Email, rule.Required, rule.Email),
		rule.Field(&f.Password, rule.Required, rule.Password, loginsec.MinLength, pwned.NotBreached, hash.Password, rule.Confirmed),
	)
}

func ResetStore(r *web.Request) *web.Response {
	form, err := r.Validate[resetForm]()
	if err != nil {
		return web.Fail(err)
	}
	if res := throttleMemberReset(r, form.Email); res != nil {
		return res
	}
	member, err := ResetPassword(r, form.Email, form.Token, form.Password)
	if err != nil {
		return web.Fail(err)
	}
	Login(r, member)
	seclog.FromRequest(r, models.SecLoginSuccess, nil, member.Email, map[string]any{"via": "member_reset", "member_id": member.ID})
	inertia.Flash(r, "status", "Your password has been reset.")
	return web.RedirectRoute(memberHome(member))
}

type accountForm struct {
	Name                 string `json:"name"`
	CurrentPassword      string `json:"current_password"`
	Password             string `json:"password"`
	PasswordConfirmation string `json:"password_confirmation"`
}

func (f *accountForm) Rules() validation.Rules {
	fields := []validation.FieldRules{
		rule.Field(&f.Name, rule.Required, rule.Max(120)),
		rule.Field(&f.CurrentPassword, rule.Max(255)),
		rule.Field(&f.Password, rule.Max(255)),
	}
	if f.Password != "" {
		fields = append(fields,
			rule.Field(&f.CurrentPassword, rule.Required),
			rule.Field(&f.Password, rule.Password, loginsec.MinLength, pwned.NotBreached, hash.Password, rule.Confirmed),
		)
	}
	return validation.For(f, fields...)
}

func AccountUpdate(r *web.Request) *web.Response {
	m := Current(r)
	form, err := r.Validate[accountForm]()
	if err != nil {
		return web.Fail(err)
	}
	if form.Password != "" && !hash.Check(form.CurrentPassword, m.Password) {
		return web.Invalid("current_password", "Enter your current password to change your password.")
	}
	if err := updateAccount(r, m, form.Name, form.Password); err != nil {
		return web.Fail(err)
	}
	if form.Password != "" {
		Login(r, m)
	}
	inertia.Flash(r, "status", "Account updated.")
	return web.RedirectRoute("public.members.account")
}
