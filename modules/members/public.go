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
	"app/internal/i18n"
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
		rule.Field(&f.Email, rule.Required.Message(i18n.Msg("validation.email_required")), rule.Email.Message(i18n.Msg("validation.email_invalid"))),
		rule.Field(&f.Password, rule.Required.Message(i18n.Msg("validation.password_required"))),
		rule.Field(&f.Website, rule.Max(0).Message(i18n.Msg("validation.honeypot"))),
		rule.Field(&f.CaptchaToken, rule.Max(2048).Message(i18n.Msg("validation.captcha_max"))),
	)
}

func LoginStore(r *web.Request) *web.Response {
	form, err := r.Validate[loginForm]()
	if err != nil {
		return i18n.Fail(r, err)
	}
	if form.Website != "" {
		return web.RedirectRoute("public.members.login")
	}
	if err := captcha.Verify(r, services.From(r).Captcha(), form.CaptchaToken, r.IP()); err != nil {
		seclog.FromRequest(r, models.SecLoginFailed, nil, form.Email, map[string]any{"reason": "captcha", "via": "member"})
		return web.Invalid("captcha_token", i18n.Localize(r, err.Error()))
	}

	limit := loginsec.LoginLimit(r)
	key := tenancy.Key(r, "member-login:"+strings.ToLower(form.Email)+"|"+r.IP())
	if _, err := rate.Check(r, key, limit); err != nil {
		if over, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return i18n.Fail(r, over.On("email", i18n.Msg("members.login_throttled")))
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
		return i18n.Invalid(r, "email", "members.credentials")
	}
	_ = rate.Clear(r, key)

	Login(r, member)
	seclog.FromRequest(r, models.SecLoginSuccess, nil, member.Email, map[string]any{"via": "member", "member_id": member.ID})
	i18n.Flash(r, "status", "members.signed_in")
	return web.RedirectRoute(memberHome(member))
}

func LogoutStore(r *web.Request) *web.Response {
	Logout(r)
	i18n.Flash(r, "status", "members.signed_out")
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
		rule.Field(&f.Email, rule.Required.Message(i18n.Msg("validation.email_required")), rule.Email.Message(i18n.Msg("validation.email_invalid"))),
		rule.Field(&f.Website, rule.Max(0).Message(i18n.Msg("validation.honeypot"))),
		rule.Field(&f.CaptchaToken, rule.Max(2048).Message(i18n.Msg("validation.captcha_max"))),
	)
}

func ForgotStore(r *web.Request) *web.Response {
	form, err := r.Validate[forgotForm]()
	if err != nil {
		return i18n.Fail(r, err)
	}
	if form.Website != "" {
		return web.RedirectRoute("public.members.login")
	}
	if err := captcha.Verify(r, services.From(r).Captcha(), form.CaptchaToken, r.IP()); err != nil {
		return web.Invalid("captcha_token", i18n.Localize(r, err.Error()))
	}
	if res := throttleMemberReset(r, form.Email); res != nil {
		return res
	}
	if err := SendPasswordResetLink(r, form.Email); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "members.reset_sent")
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
		rule.Field(&f.Token, rule.Required.Message(i18n.Msg("validation.token_required"))),
		rule.Field(&f.Email, rule.Required.Message(i18n.Msg("validation.email_required")), rule.Email.Message(i18n.Msg("validation.email_invalid"))),
		rule.Field(&f.Password, rule.Required.Message(i18n.Msg("validation.password_required")), rule.Password, loginsec.MinLength, pwned.NotBreached, hash.Password, rule.Confirmed.Message(i18n.Msg("validation.password_confirmed"))),
	)
}

func ResetStore(r *web.Request) *web.Response {
	form, err := r.Validate[resetForm]()
	if err != nil {
		return i18n.Fail(r, err)
	}
	if res := throttleMemberReset(r, form.Email); res != nil {
		return res
	}
	member, err := ResetPassword(r, form.Email, form.Token, form.Password)
	if err != nil {
		return i18n.Fail(r, err)
	}
	Login(r, member)
	seclog.FromRequest(r, models.SecLoginSuccess, nil, member.Email, map[string]any{"via": "member_reset", "member_id": member.ID})
	i18n.Flash(r, "status", "members.password_reset")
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
		rule.Field(&f.Name, rule.Required.Message(i18n.Msg("validation.name_required")), rule.Max(120).Message(i18n.Msg("validation.name_max"))),
		rule.Field(&f.CurrentPassword, rule.Max(255).Message(i18n.Msg("validation.password_max"))),
		rule.Field(&f.Password, rule.Max(255).Message(i18n.Msg("validation.password_max"))),
	}
	if f.Password != "" {
		fields = append(fields,
			rule.Field(&f.CurrentPassword, rule.Required.Message(i18n.Msg("validation.current_password_required"))),
			rule.Field(&f.Password, rule.Password, loginsec.MinLength, pwned.NotBreached, hash.Password, rule.Confirmed.Message(i18n.Msg("validation.password_confirmed"))),
		)
	}
	return validation.For(f, fields...)
}

func AccountUpdate(r *web.Request) *web.Response {
	m := Current(r)
	form, err := r.Validate[accountForm]()
	if err != nil {
		return i18n.Fail(r, err)
	}
	if form.Password != "" && !hash.Check(form.CurrentPassword, m.Password) {
		return i18n.Invalid(r, "current_password", "members.current_password")
	}
	if err := updateAccount(r, m, form.Name, form.Password); err != nil {
		return web.Fail(err)
	}
	if form.Password != "" {
		Login(r, m)
	}
	i18n.Flash(r, "status", "members.account_updated")
	return web.RedirectRoute("public.members.account")
}
