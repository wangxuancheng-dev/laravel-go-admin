package registrations

import (
	"fmt"

	"go.laravel.com/web"

	"app/internal/tenancy"
)

func consumeInvite(r *web.Request, code string) (bool, error) {
	if code == "" {
		return false, nil
	}
	key := fmt.Sprintf("invite:%s", code)
	cache := tenancy.Cache(tenancy.Platform(r))
	tenantCode, ok, err := cache.Get[string](r, key)
	if err != nil {
		return false, err
	}
	if !ok {
		return false, nil
	}
	current := tenancy.From(r).Tenant
	if current == nil || current.Code != tenantCode {
		return false, nil
	}
	_ = cache.Forget(r, key)
	return true, nil
}
