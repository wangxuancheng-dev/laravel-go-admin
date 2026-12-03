package apitokens

import (
	"errors"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/authz"
	"app/internal/tenancy"
)

type Issue struct {
	Email     string `json:"email" transform:"lowercase"`
	Password  string `json:"password"`
	Name      string `json:"name"`
	ExpiresIn int    `json:"expires_in"`
}

func (f *Issue) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email),
		rule.Field(&f.Password, rule.Required),
		rule.Field(&f.Name, rule.Max(100)),
		rule.Field(&f.ExpiresIn, rule.Min(0), rule.Max(365*24*3600)),
	)
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Issue]()
	if err != nil {
		return web.Fail(err)
	}

	limit := rate.PerMinute(5)
	key := tenancy.Key(r, "api-token:"+strings.ToLower(form.Email)+"|"+r.IP())

	if _, err := rate.Check(r, key, limit); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(tooMany.On("email", "Too many login attempts. Please try again later."))
		}
		return web.Fail(err)
	}

	plain, token, err := actions.IssueToken(r, actions.IssueTokenInput{
		Email: form.Email, Password: form.Password, Name: form.Name, ExpiresIn: form.ExpiresIn,
	})
	if err != nil {
		if actions.IsBadCredentials(err) {
			_ = rate.Hit(r, key, limit)
			return web.Invalid("email", "These credentials do not match our records.")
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
	tokens, err := actions.ListTokensForUser(r, authz.User(r).ID)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"data": tokens})
}

func Destroy(r *web.Request) *web.Response {
	if err := actions.RevokeTokenByPlain(r, r.BearerToken()); err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]string{"status": "revoked"})
}

func DestroyOne(r *web.Request) *web.Response {
	id, err := r.PathInt("token")
	if err != nil {
		return web.Fail(auth.Deny("Token not found."))
	}
	if err := actions.RevokeTokenForUser(r, authz.User(r).ID, id); err != nil {
		return web.Fail(err)
	}
	return web.NoContent()
}
