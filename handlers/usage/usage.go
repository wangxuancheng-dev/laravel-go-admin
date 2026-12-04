package usage

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/internal/metering"
)

func Show(r *web.Request) *web.Response {
	days := metering.LastDays(r, metering.KeepDays)
	if r.ExpectsJSON() {
		return web.JSON(map[string]any{"days": days})
	}
	return inertia.Render("admin/usage/Show", inertia.Props{"days": days})
}
