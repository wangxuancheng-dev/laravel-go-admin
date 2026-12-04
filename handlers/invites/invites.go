package invites

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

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
	r.Session().Flash("status", "Invite link created: "+link)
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
	r.Session().Flash("status", "Invite revoked.")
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

// Consume marks a valid invite used for the current tenant host.
func Consume(r *web.Request, code string) (bool, error) {
	if code == "" {
		return false, nil
	}
	now := date.Now(r)
	invite, err := model.Query[models.TenantInvite]().Where("code", "=", code).First(r)
	if err != nil {
		var notFound *db.NotFoundError
		if errors.As(err, &notFound) {
			return false, nil
		}
		return false, err
	}
	if !invite.IsOpen(now) {
		return false, nil
	}
	tenant, err := model.Query[models.Tenant]().Find(r, invite.TenantID)
	if err != nil {
		return false, err
	}
	current := tenancy.From(r).Tenant
	if current == nil || current.Code != tenant.Code {
		return false, nil
	}
	if err := model.Update(r, &invite, db.Values{"consumed_at": now}); err != nil {
		return false, err
	}
	return true, nil
}

func randomCode(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
