package registrations

import (
	"errors"

	"context"
	"os"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/events"
	"app/internal/captcha"
	"app/internal/i18n"
	"app/internal/loginsec"
	"app/internal/module"
	"app/internal/pwned"
	"app/internal/tenancy"
	"app/mails"
	"app/services"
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
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(150), actions.EmailUnique(0)),
		rule.Field(&f.Password, rule.Required, rule.Password, loginsec.MinLength, pwned.NotBreached, hash.Password, rule.Confirmed),
		rule.Field(&f.Website, rule.Max(0)),
		rule.Field(&f.CaptchaToken, rule.Max(2048)),
	)
}

func Create(r *web.Request) *web.Response {
	if !Open(r) {
		return web.Abort(404)
	}
	props := inertia.Props(captcha.PageProps(r, services.From(r).Captcha()))
	props["invite"] = r.URL.Query().Get("invite")
	return inertia.Render("auth/Register", props)
}

func Store(r *web.Request) *web.Response {
	if !Open(r) {
		return web.Abort(404)
	}
	form, err := r.Validate[SignUp]()
	if err != nil {
		return web.Fail(err)
	}
	if form.Website != "" {
		return web.RedirectRoute("login")
	}
	if err := captcha.Verify(r, services.From(r).Captcha(), form.CaptchaToken, r.IP()); err != nil {
		key := "auth.captcha_failed"
		if errors.Is(err, captcha.ErrUnavailable) {
			key = "auth.captcha_unavailable"
		}
		return i18n.Invalid(r, "captcha_token", key)
	}
	needInvite := InviteRequired(r)
	if needInvite && form.Invite == "" {
		return i18n.Invalid(r, "invite", "registrations.invite_required")
	}

	user, err := actions.CreateUser(r, actions.UserInput{
		Name: form.Name, Email: form.Email, Password: form.Password, SkipVerify: true,
	})
	if errors.Is(err, actions.ErrUserLimit) {
		return i18n.Invalid(r, "email", "users.workspace_limit")
	}
	if err != nil {
		return web.Fail(err)
	}
	if tenancy.Enabled(r) && tenancy.ScopeOf(r) == module.Tenant && form.Invite != "" {
		ok, inviteErr := consumeInvite(r, form.Invite)
		if inviteErr != nil {
			_ = actions.ForceDeleteUser(r, &user)
			return web.Fail(inviteErr)
		}
		if !ok && needInvite {
			_ = actions.ForceDeleteUser(r, &user)
			return i18n.Invalid(r, "invite", "registrations.invite_required")
		}
	}
	events.Publish(r, events.UserCreated{UserID: user.ID, Email: user.Email, Name: user.Name})
	if err := auth.Login(r, &user, false); err != nil {
		return web.Fail(err)
	}
	tenancy.BindSession(r)
	actions.StampSession(r)
	_ = mails.SendVerificationLink(r, &user)
	i18n.Flash(r, "status", "members.register_created")
	return web.RedirectRoute("verification.notice")
}

// Open reports whether new accounts may sign up on this console: social
// login checks it too before creating an account.
func Open(ctx context.Context) bool {
	if !envTrue("AUTH_REGISTER") {
		return false
	}
	return !tenancy.Enabled(ctx) || tenancy.ScopeOf(ctx) != module.Platform
}

// InviteRequired reports whether sign-ups on this tenant need an invite.
func InviteRequired(ctx context.Context) bool {
	return tenancy.Enabled(ctx) && tenancy.ScopeOf(ctx) == module.Tenant && envTrue("AUTH_REGISTER_REQUIRE_INVITE")
}

func envTrue(key string) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	return v == "1" || v == "true" || v == "yes"
}
