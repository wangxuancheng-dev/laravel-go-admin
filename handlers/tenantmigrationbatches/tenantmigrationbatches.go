package tenantmigrationbatches

import (
	"strconv"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/i18n"
	"app/jobs"
)

type Form struct {
	IDs []int64 `json:"ids"`
}

func (f *Form) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.IDs, rule.Max(100)))
}

// Store queues migrate operations for the selected tenants (ids), or for every
// ready/suspended tenant when ids is empty — the same set as tenants:migrate --queue.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}

	queued, busy, err := jobs.QueueTenantMigrations(r, authz.User(r), form.IDs)
	if err != nil {
		return web.Fail(err)
	}

	selected := len(form.IDs) > 0
	switch {
	case queued == 0 && busy == 0:
		if selected {
			i18n.Flash(r, "status", "tenants.migrations_none_selected")
		} else {
			i18n.Flash(r, "status", "tenants.migrations_none")
		}
	case queued == 0:
		i18n.Flash(r, "error", "tenants.migrations_all_busy")
	case busy == 0:
		i18n.Flash(r, "status", "tenants.migrations_queued", "count", strconv.Itoa(queued))
	default:
		i18n.Flash(r, "status", "tenants.migrations_queued_busy", "queued", strconv.Itoa(queued), "busy", strconv.Itoa(busy))
	}
	return web.Redirect("/platform/operations?kind=migrate")
}
