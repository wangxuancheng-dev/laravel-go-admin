package apitokens

import (
	"errors"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/authz"
	"app/internal/loginsec"
	"app/internal/tenancy"
)

type Issue struct {
	Email     string `json:"email" transform:"lowercase"`
	Password  string `json:"password"`
	Name      string `json:"name"`
	ExpiresIn int    `json:"expires_in"`
	OTP       string `json:"otp"`
}

func (f *Issue) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email),
		rule.Field(&f.Password, rule.Required),
		rule.Field(&f.Name, rule.Max(100)),
		rule.Field(&f.ExpiresIn, rule.Min(0), rule.Max(365*24*3600)),
		rule.Field(&f.OTP, rule.Max(64)),
	)
}

type SessionIssue struct {
	Name      string `json:"name"`
	ExpiresIn int    `json:"expires_in"`
}

func (f *SessionIssue) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(100)),
		rule.Field(&f.ExpiresIn, rule.Min(0), rule.Max(365*24*3600)),
	)
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Issue]()
	if err != nil {
		return web.Fail(err)
	}

	// The console's sign-in lockout and counter: tries here and on the login
	// page add up.
	limit := loginsec.LoginLimit(r)
	key := tenancy.Key(r, "login:"+strings.ToLower(form.Email)+"|"+r.IP())

	if _, err := rate.Check(r, key, limit); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(tooMany.On("email", "Too many login attempts. Please try again later."))
		}
		return web.Fail(err)
	}

	plain, token, err := actions.IssueToken(r, actions.IssueTokenInput{
		Email: form.Email, Password: form.Password, Name: form.Name, ExpiresIn: form.ExpiresIn, OTP: form.OTP,
	})
	if err != nil {
		if actions.IsBadCredentials(err) {
			_ = rate.Hit(r, key, limit)
			return web.Invalid("email", "These credentials do not match our records.")
		}
		if actions.IsUnverifiedEmail(err) {
			return web.Invalid("email", "Verify your email address before issuing an API token.")
		}
		if actions.IsInvalidOTP(err) {
			return web.Invalid("otp", err.Error())
		}
		if errors.Is(err, actions.ErrTwoFactorRequired) {
			return web.Invalid("otp", "Set up two-factor authentication in the console before issuing an API token.")
		}
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(tooMany.On("otp", "Too many attempts. Please try again later."))
		}
		return web.Fail(err)
	}

	_ = rate.Clear(r, key)

	return web.JSON(map[string]any{
		"token":      plain,
		"token_type": "Bearer",
		"name":       token.Name,
		"expires_at": token.ExpiresAt,
		"created_at": token.CreatedAt,
	})
}

func Index(r *web.Request) *web.Response {
	if res := denyScopedClient(r); res != nil {
		return res
	}
	tokens, err := actions.ListTokensForUser(r, authz.User(r).ID)
	if err != nil {
		return web.Fail(err)
	}
	if r.ExpectsJSON() {
		return web.JSON(map[string]any{"data": tokens})
	}
	return inertia.Render("admin/api-tokens/Index", inertia.Props{
		"tokens": tokens,
		"plain":  r.Session().Get("api_token_plain"),
	})
}

func StoreForSession(r *web.Request) *web.Response {
	if res := denyScopedClient(r); res != nil {
		return res
	}
	form, err := r.Validate[SessionIssue]()
	if err != nil {
		return web.Fail(err)
	}
	user := authz.User(r)
	plain, token, err := actions.IssueTokenForUser(r, user.ID, form.Name, form.ExpiresIn)
	if err != nil {
		return web.Fail(err)
	}
	r.Session().Flash("api_token_plain", plain)
	inertia.Flash(r, "status", "Personal access token created. Copy it now; it is shown once.")
	_ = token
	return web.Redirect(tenancy.Path(r, "/api-tokens"))
}

func Destroy(r *web.Request) *web.Response {
	if res := denyScopedClient(r); res != nil {
		return res
	}
	if err := actions.RevokeTokenByPlain(r, r.BearerToken()); err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]string{"status": "revoked"})
}

func DestroyOne(r *web.Request) *web.Response {
	if res := denyScopedClient(r); res != nil {
		return res
	}
	id, err := r.PathInt("token")
	if err != nil {
		return web.Fail(auth.Deny("Token not found."))
	}
	if err := actions.RevokeTokenForUser(r, authz.User(r).ID, id); err != nil {
		return web.Fail(err)
	}
	if r.ExpectsJSON() {
		return web.NoContent()
	}
	inertia.Flash(r, "status", "Token revoked.")
	return web.Redirect(tenancy.Path(r, "/api-tokens"))
}

func denyScopedClient(r *web.Request) *web.Response {
	if authz.IsService(r) {
		return web.Fail(auth.Deny("Service accounts have no personal access tokens."))
	}
	scopes := authz.Scopes(r)
	if len(scopes) == 0 {
		return nil
	}
	if len(scopes) == 1 && scopes[0] == "*" {
		return nil
	}
	return web.Fail(auth.Deny("API client keys cannot manage personal access tokens."))
}
