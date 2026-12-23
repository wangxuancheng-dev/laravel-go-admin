package members

import (
	"errors"

	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/captcha"
	"app/internal/i18n"
	"app/internal/loginsec"
	"app/internal/pwned"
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
		rule.Field(&f.Email, rule.Required.Message("Email is required."), rule.Email.Message("Enter a valid email.")),
		rule.Field(&f.Password, rule.Required.Message("Password is required.")),
		rule.Field(&f.Website, rule.Max(0).Message("This field must be empty.")),
		rule.Field(&f.CaptchaToken, rule.Max(2048).Message("Captcha token is too long.")),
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
		return i18n.InvalidText(r, "captcha_token", i18n.TextOf(err))
	}

	throttle := loginsec.Throttle{Prefix: "member-login", Email: form.Email, IP: r.IPNetwork()}
	if err := throttle.Check(r); err != nil {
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
		throttle.Failed(r)
		seclog.FromRequest(r, models.SecLoginFailed, nil, form.Email, map[string]any{"reason": "credentials", "via": "member"})
		return i18n.Invalid(r, "email", "These credentials do not match our records.")
	}
	throttle.Succeeded(r)

	Login(r, member)
	seclog.FromRequest(r, models.SecLoginSuccess, nil, member.Email, map[string]any{"via": "member", "member_id": member.ID})
	i18n.Flash(r, "status", "Signed in.")
	return web.RedirectRoute(memberHome(member))
}

func LogoutStore(r *web.Request) *web.Response {
	Logout(r)
	i18n.Flash(r, "status", "Signed out.")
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
		rule.Field(&f.Email, rule.Required.Message("Email is required."), rule.Email.Message("Enter a valid email.")),
		rule.Field(&f.Website, rule.Max(0).Message("This field must be empty.")),
		rule.Field(&f.CaptchaToken, rule.Max(2048).Message("Captcha token is too long.")),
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
		return i18n.InvalidText(r, "captcha_token", i18n.TextOf(err))
	}
	if res := throttleMemberReset(r, form.Email); res != nil {
		return res
	}
	if err := SendPasswordResetLink(r, form.Email); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "If that email has an account, we've sent it a reset link.")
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
		rule.Field(&f.Token, rule.Required.Message("Token is required.")),
		rule.Field(&f.Email, rule.Required.Message("Email is required."), rule.Email.Message("Enter a valid email.")),
		rule.Field(&f.Password, rule.Required.Message("Password is required."), rule.Password, loginsec.MinLength, pwned.NotBreached, hash.Password, rule.Confirmed.Message("Password confirmation does not match.")),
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
	i18n.Flash(r, "status", "Your password has been reset.")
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
		rule.Field(&f.Name, rule.Required.Message("Name is required."), rule.Max(120).Message("Name must not be greater than 120 characters.")),
		rule.Field(&f.CurrentPassword, rule.Max(255).Message("Password must not be greater than 255 characters.")),
		rule.Field(&f.Password, rule.Max(255).Message("Password must not be greater than 255 characters.")),
	}
	if f.Password != "" {
		fields = append(fields,
			rule.Field(&f.CurrentPassword, rule.Required.Message("Current password is required.")),
			rule.Field(&f.Password, rule.Password, loginsec.MinLength, pwned.NotBreached, hash.Password, rule.Confirmed.Message("Password confirmation does not match.")),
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
		return i18n.Invalid(r, "current_password", "Enter your current password to change your password.")
	}
	if err := updateAccount(r, m, form.Name, form.Password); err != nil {
		return web.Fail(err)
	}
	if form.Password != "" {
		Login(r, m)
	}
	i18n.Flash(r, "status", "Account updated.")
	return web.RedirectRoute("public.members.account")
}
