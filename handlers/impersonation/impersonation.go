package impersonation

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/authz"
	"app/internal/i18n"
	"app/internal/softdelete"
	"app/internal/tenancy"
	"app/models"
	"app/oplog"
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
	if !tenant.IsServing() {
		i18n.Flash(r, "error", "Tenant must be ready for impersonation.")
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
	if user.IsDisabled() {
		return web.Fail(auth.Deny("That account has been disabled."))
	}

	operator := authz.User(r)
	host := tenant.Code + "." + tenancy.ConfigFrom(r).BaseDomain
	mode := form.Mode
	if mode == "" {
		mode = "token"
	}

	oplog.SetChanges(r, nil, map[string]any{
		"tenant": tenant.Code, "email": user.Email, "mode": mode, "operator_id": operator.ID,
	})
	seclog.FromRequest(r, models.SecImpersonation, &operator.ID, operator.Email, map[string]any{
		"tenant": tenant.Code, "target_email": user.Email, "mode": mode, "phase": "issue",
	})

	if mode == "session" {
		code, err := randomCode(24)
		if err != nil {
			return web.Fail(err)
		}
		key := fmt.Sprintf("impersonate:%s", code)
		payload := map[string]any{
			"user_id":     user.ID,
			"operator_id": operator.ID,
			"email":       operator.Email,
		}
		if err := tenancy.Cache(tenantCtx).Put(tenantCtx, key, payload, 5*time.Minute); err != nil {
			return web.Fail(err)
		}
		link := tenancy.TenantURL(r, tenant.Code, "/impersonate/"+code)
		out := map[string]any{
			"mode":      "session",
			"url":       link,
			"tenant":    tenant.Code,
			"email":     user.Email,
			"host_hint": host,
		}
		if r.ExpectsJSON() {
			return web.Created(out)
		}
		r.Session().Flash("impersonation", out)
		i18n.Flash(r, "status", "Impersonation link created. Open it within 5 minutes.")
		return web.RedirectRoute("platform.tenants.show", "tenant", tenant.ID)
	}

	plain, token, err := actions.IssueTokenForUser(tenantCtx, user.ID, "impersonation", 3600)
	if err != nil {
		return web.Fail(err)
	}
	seclog.Record(tenantCtx, models.SecImpersonation, &user.ID, user.Email, r.IP(), r.Header.Get("User-Agent"), map[string]any{
		"via": "token", "operator_id": operator.ID, "operator_email": operator.Email, "phase": "issue",
	})

	out := map[string]any{
		"mode":       "token",
		"token":      plain,
		"token_type": "Bearer",
		"expires_at": token.ExpiresAt,
		"tenant":     tenant.Code,
		"email":      user.Email,
		"host_hint":  host,
	}
	if r.ExpectsJSON() {
		return web.Created(out)
	}
	r.Session().Flash("impersonation", out)
	i18n.Flash(r, "status", "Impersonation token issued. Copy it now; it is shown once.")
	return web.RedirectRoute("platform.tenants.show", "tenant", tenant.ID)
}

type consumePayload struct {
	UserID        int64  `json:"user_id"`
	OperatorID    int64  `json:"operator_id"`
	OperatorEmail string `json:"email"`
}

// ShowConfirm renders a confirm page for GET so link-preview bots cannot burn the code.
func ShowConfirm(r *web.Request) *web.Response {
	code := r.PathValue("code")
	key := fmt.Sprintf("impersonate:%s", code)
	_, ok, err := tenancy.Cache(r).Get[consumePayload](r, key)
	if err != nil {
		return web.Fail(err)
	}
	if !ok {
		return web.Fail(auth.Deny("This impersonation link is invalid or expired."))
	}
	return inertia.Render("auth/Impersonate", inertia.Props{"code": code})
}

// Consume exchanges a one-time code for a tenant session login (POST only).
func Consume(r *web.Request) *web.Response {
	code := r.PathValue("code")
	key := fmt.Sprintf("impersonate:%s", code)
	payload, ok, err := tenancy.Cache(r).Pull[consumePayload](r, key)
	if err != nil {
		return web.Fail(err)
	}
	if !ok || payload.UserID == 0 {
		return web.Fail(auth.Deny("This impersonation link is invalid or expired."))
	}

	user, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).Find(r, payload.UserID)
	if err != nil {
		return web.Fail(err)
	}
	if user.IsDisabled() {
		return web.Fail(auth.Deny("This account has been disabled."))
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
		"email":          user.Email,
		"name":           user.Name,
		"tenant":         tenantCode,
		"operator_id":    payload.OperatorID,
		"operator_email": payload.OperatorEmail,
	})
	actions.StampSession(r)
	seclog.FromRequest(r, models.SecImpersonation, &user.ID, user.Email, map[string]any{
		"via": "session_link", "operator_id": payload.OperatorID, "operator_email": payload.OperatorEmail, "phase": "consume",
	})
	i18n.Flash(r, "status", "You are signed in via platform impersonation.")
	return web.RedirectRoute("dashboard")
}

// Leave ends an impersonation session (logs out; there is no original operator session to restore).
func Leave(r *web.Request) *web.Response {
	if user := models.CurrentUser(r); user != nil {
		meta := map[string]any{"via": "impersonation_leave"}
		if info, _ := r.Session().Get("impersonating").(map[string]any); info != nil {
			meta["operator_id"] = info["operator_id"]
			meta["operator_email"] = info["operator_email"]
		}
		seclog.FromRequest(r, models.SecLogout, &user.ID, user.Email, meta)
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
