package tenantmigrationbatches

import (
	"fmt"

	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authz"
	"app/jobs"
)

type Form struct {
	IDs        []int64 `json:"ids"`
	BehindOnly bool    `json:"behind_only"`
}

func (f *Form) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.IDs, rule.Max(100)))
}

// Store queues migrate operations for the selected tenants (ids), or for every
// ready/suspended tenant when ids is empty — the same set as tenants:migrate --queue.
// behind_only limits the set to tenants whose schema is behind or whose latest
// migrate failed.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}

	queued, busy, err := jobs.QueueTenantMigrations(r, authz.User(r), form.IDs, form.BehindOnly)
	if err != nil {
		return web.Fail(err)
	}

	selected := len(form.IDs) > 0
	switch {
	case queued == 0 && busy == 0:
		switch {
		case form.BehindOnly && selected:
			inertia.Flash(r, "status", "No selected tenants need a migration.")
		case form.BehindOnly:
			inertia.Flash(r, "status", "No tenants need a migration.")
		case selected:
			inertia.Flash(r, "status", "No selected ready or suspended tenants to migrate.")
		default:
			inertia.Flash(r, "status", "No ready or suspended tenants to migrate.")
		}
	case queued == 0:
		inertia.Flash(r, "error", "Every selected tenant already has an operation running.")
	case busy == 0:
		inertia.Flash(r, "status", fmt.Sprintf("Queued migrations for %d tenants.", queued))
	default:
		inertia.Flash(r, "status", fmt.Sprintf("Queued migrations for %d tenants. %d skipped (busy).", queued, busy))
	}
	return web.Redirect("/platform/operations?kind=migrate")
}
