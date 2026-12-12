package members

import (
	"errors"

	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/captcha"
	"app/internal/i18n"
	"app/internal/loginsec"
	"app/internal/pwned"
	"app/models"
	"app/seclog"
	"app/services"
)

func RegisterCreate(r *web.Request) *web.Response {
	props := inertia.Props(captcha.PageProps(r, services.From(r).Captcha()))
	return inertia.Render("public/members/Register", props)
}

type registerForm struct {
	Name                 string `json:"name"`
	Email                string `json:"email" transform:"lowercase"`
	Password             string `json:"password"`
	PasswordConfirmation string `json:"password_confirmation"`
	Website              string `json:"website"`
	CaptchaToken         string `json:"captcha_token"`
}

func (f *registerForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required.Message(i18n.Msg("validation.name_required")), rule.Max(120).Message(i18n.Msg("validation.name_max"))),
		rule.Field(&f.Email, rule.Required.Message(i18n.Msg("validation.email_required")), rule.Email.Message(i18n.Msg("validation.email_invalid")), rule.Max(255).Message(i18n.Msg("validation.email_max")), emailUnique(0)),
		rule.Field(&f.Password, rule.Required.Message(i18n.Msg("validation.password_required")), rule.Password, loginsec.MinLength, pwned.NotBreached, hash.Password, rule.Confirmed.Message(i18n.Msg("validation.password_confirmed"))),
		rule.Field(&f.Website, rule.Max(0).Message(i18n.Msg("validation.honeypot"))),
		rule.Field(&f.CaptchaToken, rule.Max(2048).Message(i18n.Msg("validation.captcha_max"))),
	)
}

func RegisterStore(r *web.Request) *web.Response {
	form, err := r.Validate[registerForm]()
	if err != nil {
		return i18n.Fail(r, err)
	}
	if form.Website != "" {
		return web.RedirectRoute("public.members.login")
	}
	if err := captcha.Verify(r, services.From(r).Captcha(), form.CaptchaToken, r.IP()); err != nil {
		return web.Invalid("captcha_token", i18n.Localize(r, err.Error()))
	}
	if res := throttleMemberRegister(r, form.Email); res != nil {
		return res
	}

	member, err := register(r, form.Name, form.Email, form.Password)
	if errors.Is(err, errLimit) {
		return i18n.Invalid(r, "email", "members.plan_limit")
	}
	if err != nil {
		return web.Fail(err)
	}
	_ = SendVerificationLink(r, &member)
	Login(r, &member)
	seclog.FromRequest(r, models.SecLoginSuccess, nil, member.Email, map[string]any{"via": "member_register", "member_id": member.ID})
	i18n.Flash(r, "status", "members.register_created")
	return web.RedirectRoute("public.members.verification.notice")
}

func VerifyNotice(r *web.Request) *web.Response {
	m := Current(r)
	if m.emailVerified() {
		return web.RedirectRoute("public.members.account")
	}
	return inertia.Render("public/members/VerifyEmail", inertia.Props{"email": m.Email})
}

func VerifyResend(r *web.Request) *web.Response {
	m := Current(r)
	if m.emailVerified() {
		return web.RedirectRoute("public.members.account")
	}
	if res := throttleMemberVerifyResend(r, m.Email); res != nil {
		return res
	}
	if err := SendVerificationLink(r, m); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "members.verify_sent")
	return web.RedirectRoute("public.members.verification.notice")
}

func VerifyEmail(r *web.Request) *web.Response {
	email := r.URL.Query().Get("email")
	token := r.PathValue("token")
	member, err := MarkEmailVerified(r, email, token)
	if err != nil {
		return i18n.Fail(r, err)
	}
	Login(r, member)
	i18n.Flash(r, "status", "members.email_verified")
	return web.RedirectRoute("public.members.account")
}
