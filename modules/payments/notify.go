package payments

import (
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/internal/module"
	"app/internal/tenancy"
)

// Notify is the unified provider callback entry: /payments/{provider}/notify.
// Providers verify the request themselves; the core applies payment updates
// on the platform database (billing and other platform-scoped charges).
func Notify(r *web.Request) *web.Response {
	return notify(r, r.RouteField("provider"))
}

// NotifyStripe keeps the historical /stripe/webhook path working for
// dashboards already pointed at it.
func NotifyStripe(r *web.Request) *web.Response {
	return notify(r, "stripe")
}

func notify(r *web.Request, name string) *web.Response {
	provider := module.PaymentProviderNamed(name)
	if provider == nil || provider.Notify == nil {
		return web.Abort(http.StatusNotFound)
	}
	result, err := provider.Notify(r)
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}

	platform := tenancy.Platform(r)
	for _, update := range result.Updates {
		if _, err := ApplyUpdate(platform, update); err != nil {
			if db.IsNotFound(err) {
				continue
			}
			return web.Fail(err)
		}
	}
	if result.Response != nil {
		return result.Response
	}
	return web.JSON(map[string]string{"received": "true"})
}
