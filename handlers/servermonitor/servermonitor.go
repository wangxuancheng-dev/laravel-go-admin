// Package servermonitor turns the platform's server monitor on and off; the
// Maintenance page (platformops) shows what it sees.
package servermonitor

import (
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/actions/servers"
	"app/internal/i18n"
	"app/oplog"
)

type Form struct {
	Enabled bool `json:"enabled"`
}

func (f *Form) Rules() validation.Rules { return validation.For(f) }

func Update(r *web.Request) *web.Response {
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}
	before, err := servers.Enabled(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := servers.SetEnabled(r, form.Enabled); err != nil {
		return web.Fail(err)
	}
	oplog.SetChanges(r, map[string]any{"enabled": before}, map[string]any{"enabled": form.Enabled})
	i18n.Flash(r, "status", "Settings saved.")
	return web.Redirect("/platform/ops?tab=servers")
}
