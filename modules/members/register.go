package members

import (
	"errors"
	"strings"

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
	props["phone_login"] = phoneLoginEnabled(r)
	props["social_providers"] = socialProviders(r)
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
		rule.Field(&f.Name, rule.Required.Message("Name is required."), rule.Max(120).Message("Name must not be greater than 120 characters.")),
		rule.Field(&f.Email, rule.Required.Message("Email is required."), rule.Email.Message("Enter a valid email."), rule.Max(255).Message("Email must not be greater than 255 characters."), emailUnique(0)),
		rule.Field(&f.Password, rule.Required.Message("Password is required."), rule.Password, loginsec.MinLength, pwned.NotBreached, hash.Password, rule.Confirmed.Message("Password confirmation does not match.")),
		rule.Field(&f.Website, rule.Max(0).Message("This field must be empty.")),
		rule.Field(&f.CaptchaToken, rule.Max(2048).Message("Captcha token is too long.")),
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
		return i18n.InvalidText(r, "captcha_token", i18n.TextOf(err))
	}
	member, res := signUp(r, form.Name, form.Email, form.Password)
	if res != nil {
		return res
	}
	Login(r, member)
	i18n.Flash(r, "status", "Account created. Please verify your email.")
	return web.RedirectRoute("public.members.verification.notice")
}

// signUp creates a self-registered member and mails the verification link,
// for the web form and the app API alike.
func signUp(r *web.Request, name, email, password string) (*Member, *web.Response) {
	if res := throttleMemberRegister(r, email); res != nil {
		return nil, res
	}
	member, err := register(r, name, email, password)
	if errors.Is(err, errLimit) {
		return nil, i18n.Invalid(r, "email", "This workspace has reached its plan's members limit.")
	}
	if err != nil {
		return nil, web.Fail(err)
	}
	_ = SendVerificationLink(r, &member)
	seclog.FromRequest(r, models.SecLoginSuccess, nil, member.Email, map[string]any{"via": "member_register", "member_id": member.ID})
	return &member, nil
}

func VerifyNotice(r *web.Request) *web.Response {
	m := Current(r)
	if m.verified() {
		return web.RedirectRoute("public.members.account")
	}
	return inertia.Render("public/members/VerifyEmail", inertia.Props{"email": m.Email})
}

func VerifyResend(r *web.Request) *web.Response {
	m := Current(r)
	if m.verified() {
		return web.RedirectRoute("public.members.account")
	}
	if res := throttleMemberVerifyResend(r, m.Email); res != nil {
		return res
	}
	if err := SendVerificationLink(r, m); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "A new verification link has been sent.")
	return web.RedirectRoute("public.members.verification.notice")
}

func VerifyEmail(r *web.Request) *web.Response {
	email := r.URL.Query().Get("email")
	token := r.PathValue("token")
	member, err := MarkEmailVerified(r, email, token)
	if err != nil {
		// A used link opened again by its signed-in member has nothing left to do.
		if m := Current(r); m != nil && m.verified() && strings.EqualFold(m.Email, strings.TrimSpace(email)) {
			return web.RedirectRoute("public.members.account")
		}
		return web.Fail(err)
	}
	Login(r, member)
	i18n.Flash(r, "status", "Your email address has been verified.")
	return web.RedirectRoute("public.members.account")
}
