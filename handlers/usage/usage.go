package usage

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/internal/features"
	"app/internal/metering"
)

func Show(r *web.Request) *web.Response {
	if !features.Enabled(r, "metering") {
		return web.Fail(auth.Deny("Usage metering is not enabled for this plan."))
	}
	days := metering.LastDays(r, metering.KeepDays)
	if r.ExpectsJSON() {
		return web.JSON(map[string]any{"days": days})
	}
	return inertia.Render("admin/usage/Show", inertia.Props{"days": days})
}
