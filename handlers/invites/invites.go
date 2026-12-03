package invites

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/internal/tenancy"
	"app/models"
)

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
	key := fmt.Sprintf("invite:%s", code)
	if err := tenancy.Cache(tenancy.Platform(r)).Put(r, key, tenant.Code, 7*24*time.Hour); err != nil {
		return web.Fail(err)
	}
	host := tenant.Code + "." + tenancy.ConfigFrom(r).BaseDomain
	link := fmt.Sprintf("http://%s/register?invite=%s", host, code)
	if r.ExpectsJSON() {
		return web.Created(map[string]any{"invite": code, "url": link, "tenant": tenant.Code})
	}
	r.Session().Flash("status", "Invite link created: "+link)
	return web.RedirectRoute("platform.tenants.show", "tenant", tenant.ID)
}

func randomCode(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
