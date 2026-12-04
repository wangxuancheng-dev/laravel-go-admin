package impersonation

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/internal/features"
	"app/internal/softdelete"
	"app/internal/tenancy"
	"app/models"
	"app/seclog"
)

type Form struct {
	Email string `json:"email" transform:"lowercase"`
	Mode  string `json:"mode"` // "token" (default) or "session"
}

func (f *Form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email),
		rule.Field(&f.Mode, rule.In("token", "session", "")),
	)
}

// Store issues a short-lived tenant API token or a one-time session login link.
func Store(r *web.Request) *web.Response {
	tenant, err := model.FromRoute[models.Tenant](r, "tenant")
	if err != nil {
		return web.Fail(err)
	}
	if !features.TenantHas(&tenant, "impersonation", date.Now(r)) {
		r.Session().Flash("status", "Impersonation is not enabled for this plan.")
		return web.RedirectRoute("platform.tenants.show", "tenant", tenant.ID)
	}
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}

	tenantCtx, err := tenancy.Enter(r, tenant)
	if err != nil {
		return web.Fail(err)
	}
	user, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).Where("email", "=", form.Email).First(tenantCtx)
	if err != nil {
		return web.Fail(auth.Deny("That user was not found in this tenant."))
	}

	host := tenant.Code + "." + tenancy.ConfigFrom(r).BaseDomain

	if form.Mode == "session" {
		code, err := randomCode(24)
		if err != nil {
			return web.Fail(err)
		}
		key := fmt.Sprintf("impersonate:%s", code)
		if err := tenancy.Cache(tenantCtx).Put(tenantCtx, key, user.ID, 5*time.Minute); err != nil {
			return web.Fail(err)
		}
		link := tenancy.TenantURL(r, tenant.Code, "/impersonate/"+code)
		payload := map[string]any{
			"mode":      "session",
			"url":       link,
			"tenant":    tenant.Code,
			"email":     user.Email,
			"host_hint": host,
		}
		if r.ExpectsJSON() {
			return web.Created(payload)
		}
		r.Session().Flash("impersonation", payload)
		r.Session().Flash("status", "Impersonation link created. Open it within 5 minutes.")
		return web.RedirectRoute("platform.tenants.show", "tenant", tenant.ID)
	}

	plain, token, err := actions.IssueTokenForUser(tenantCtx, user.ID, "impersonation", 3600)
	if err != nil {
		return web.Fail(err)
	}

	payload := map[string]any{
		"mode":       "token",
		"token":      plain,
		"token_type": "Bearer",
		"expires_at": token.ExpiresAt,
		"tenant":     tenant.Code,
		"email":      user.Email,
		"host_hint":  host,
	}
	if r.ExpectsJSON() {
		return web.Created(payload)
	}
	r.Session().Flash("impersonation", payload)
	r.Session().Flash("status", "Impersonation token issued. Copy it now; it is shown once.")
	return web.RedirectRoute("platform.tenants.show", "tenant", tenant.ID)
}

// Consume exchanges a one-time code for a tenant session login.
func Consume(r *web.Request) *web.Response {
	code := r.PathValue("code")
	key := fmt.Sprintf("impersonate:%s", code)
	userID, ok, err := tenancy.Cache(r).Pull[int64](r, key)
	if err != nil {
		return web.Fail(err)
	}
	if !ok {
		return web.Fail(auth.Deny("This impersonation link is invalid or expired."))
	}

	user, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).Find(r, userID)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Login(r, &user, false); err != nil {
		return web.Fail(err)
	}
	tenancy.BindSession(r)
	tenantCode := ""
	if tenant := tenancy.From(r).Tenant; tenant != nil {
		tenantCode = tenant.Code
	}
	r.Session().Put("impersonating", map[string]any{
		"email":  user.Email,
		"name":   user.Name,
		"tenant": tenantCode,
	})
	seclog.FromRequest(r, models.SecImpersonation, &user.ID, user.Email, map[string]any{"via": "session_link"})
	r.Session().Flash("status", "You are signed in via platform impersonation.")
	return web.RedirectRoute("dashboard")
}

// Leave ends an impersonation session (logs out; there is no original operator session to restore).
func Leave(r *web.Request) *web.Response {
	if user := models.CurrentUser(r); user != nil {
		seclog.FromRequest(r, models.SecLogout, &user.ID, user.Email, map[string]any{"via": "impersonation_leave"})
	}
	r.Session().Forget("impersonating")
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}
	inertia.ClearHistory(r)
	return web.RedirectRoute("login")
}

func randomCode(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
