package invites

import (
	"crypto/rand"
	"encoding/hex"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/internal/i18n"
	"app/internal/tenancy"
	"app/models"
)

const inviteTTL = 7 * 24 * time.Hour

// Store creates a short-lived invite code for a tenant (platform operators).
func Store(r *web.Request) *web.Response {
	tenant, err := model.FromRoute[models.Tenant](r, "tenant")
	if err != nil {
		return web.Fail(err)
	}
	code, err := randomCode(16)
	if err != nil {
		return web.Fail(err)
	}
	now := date.Now(r)
	invite := models.TenantInvite{
		TenantID:  tenant.ID,
		Code:      code,
		ExpiresAt: now.Add(inviteTTL),
	}
	if err := model.Create(r, &invite); err != nil {
		return web.Fail(err)
	}
	link := tenancy.TenantURL(r, tenant.Code, "/register") + "?invite=" + code
	if r.ExpectsJSON() {
		return web.Created(map[string]any{
			"id": invite.ID, "invite": code, "url": link, "tenant": tenant.Code, "expires_at": invite.ExpiresAt,
		})
	}
	i18n.Flash(r, "status", "Invite link created.")
	inertia.Flash(r, "invite_link", link)
	return web.RedirectRoute("platform.tenants.show", "tenant", tenant.ID)
}

// Destroy revokes an unused invite.
func Destroy(r *web.Request) *web.Response {
	tenant, err := model.FromRoute[models.Tenant](r, "tenant")
	if err != nil {
		return web.Fail(err)
	}
	invite, err := model.FromRoute[models.TenantInvite](r, "invite")
	if err != nil {
		return web.Fail(err)
	}
	if invite.TenantID != tenant.ID {
		return web.Abort(404)
	}
	if err := model.Delete(r, &invite); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "Invite revoked.")
	return web.RedirectRoute("platform.tenants.show", "tenant", tenant.ID)
}

// OpenForTenant returns non-consumed, non-expired invites for a tenant.
func OpenForTenant(r *web.Request, tenantID int64) ([]models.TenantInvite, error) {
	now := date.Now(r)
	return model.Query[models.TenantInvite]().
		Where("tenant_id", "=", tenantID).
		WhereNull("consumed_at").
		Where("expires_at", ">", now).
		OrderByDesc("id").
		Limit(50).
		Get(r)
}

// Consume marks a valid invite used for the current tenant host. Invites live
// in the platform database; the conditional update claims each one only once.
func Consume(r *web.Request, code string) (bool, error) {
	current := tenancy.From(r).Tenant
	if code == "" || current == nil {
		return false, nil
	}
	now := date.Now(r)
	claimed, err := model.Query[models.TenantInvite]().
		Where("code", "=", code).
		Where("tenant_id", "=", current.ID).
		WhereNull("consumed_at").
		Where("expires_at", ">", now).
		Update(tenancy.Platform(r), db.Values{"consumed_at": now})
	if err != nil {
		return false, err
	}
	return claimed > 0, nil
}

func randomCode(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
