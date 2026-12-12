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
		rule.Field(&f.Name, rule.Required, rule.Max(120)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255), emailUnique(0)),
		rule.Field(&f.Password, rule.Required, rule.Password, loginsec.MinLength, pwned.NotBreached, hash.Password, rule.Confirmed),
		rule.Field(&f.Website, rule.Max(0)),
		rule.Field(&f.CaptchaToken, rule.Max(2048)),
	)
}

func RegisterStore(r *web.Request) *web.Response {
	form, err := r.Validate[registerForm]()
	if err != nil {
		return web.Fail(err)
	}
	if form.Website != "" {
		return web.RedirectRoute("public.members.login")
	}
	if err := captcha.Verify(r, services.From(r).Captcha(), form.CaptchaToken, r.IP()); err != nil {
		return web.Invalid("captcha_token", err.Error())
	}
	if res := throttleMemberRegister(r, form.Email); res != nil {
		return res
	}

	member, err := register(r, form.Name, form.Email, form.Password)
	if errors.Is(err, errLimit) {
		return web.Invalid("email", "This workspace has reached its plan's members limit.")
	}
	if err != nil {
		return web.Fail(err)
	}
	_ = SendVerificationLink(r, &member)
	Login(r, &member)
	seclog.FromRequest(r, models.SecLoginSuccess, nil, member.Email, map[string]any{"via": "member_register", "member_id": member.ID})
	inertia.Flash(r, "status", "Account created. Please verify your email.")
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
	inertia.Flash(r, "status", "A new verification link has been sent.")
	return web.RedirectRoute("public.members.verification.notice")
}

func VerifyEmail(r *web.Request) *web.Response {
	email := r.URL.Query().Get("email")
	token := r.PathValue("token")
	member, err := MarkEmailVerified(r, email, token)
	if err != nil {
		return web.Fail(err)
	}
	Login(r, member)
	inertia.Flash(r, "status", "Your email address has been verified.")
	return web.RedirectRoute("public.members.account")
}

func throttleMemberRegister(r *web.Request, email string) *web.Response {
	limit := rate.PerMinute(5)
	key := tenancy.Key(r, "member-register:"+strings.ToLower(email)+"|"+r.IP())
	if _, err := rate.Attempt(r, key, limit); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(tooMany.On("email", "Too many registration attempts. Please try again later."))
		}
		return web.Fail(err)
	}
	return nil
}

func throttleMemberVerifyResend(r *web.Request, email string) *web.Response {
	limit := rate.PerMinute(3)
	key := tenancy.Key(r, "member-verify-resend:"+strings.ToLower(email)+"|"+r.IP())
	if _, err := rate.Attempt(r, key, limit); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(tooMany.On("email", "Too many resend attempts. Please try again later."))
		}
		return web.Fail(err)
	}
	return nil
}
