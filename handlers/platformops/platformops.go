// Package platformops exposes a small allowlist of safe platform maintenance
// actions (clear cache, restart queues) and a read-only migration status list.
package platformops

import (
	"fmt"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authz"
	"app/database/migrations"
	"app/internal/tenancy"
	"app/seclog"
)

const (
	actionCacheClear   = "cache_clear"
	actionQueueRestart = "queue_restart"
)

type actionDef struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	HasStore    bool   `json:"has_store"`
}

type migrationRow struct {
	Name    string `json:"name"`
	Batch   int    `json:"batch"`
	Pending bool   `json:"pending"`
}

type RunForm struct {
	Store string `json:"store"`
}

func (f *RunForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Store, rule.Max(50), rule.In("", "memory", "database", "redis", "failover", "discard")),
	)
}

func Index(r *web.Request) *web.Response {
	cfg := config.From(r).Cache
	rows, err := migrationRows(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("platform/ops/Index", inertia.Props{
		"actions": []actionDef{
			{
				ID:          actionCacheClear,
				Title:       "Clear cache",
				Description: "Flushes the application cache store (same as cache:clear).",
				HasStore:    true,
			},
			{
				ID:          actionQueueRestart,
				Title:       "Restart queues",
				Description: "Signals queue workers to restart after their current job (same as queue:restart).",
			},
		},
		"cache_store": cfg.Store,
		"migrations":  rows,
	})
}

// Run performs one allowlisted mutating action.
func Run(r *web.Request) *web.Response {
	action := r.PathValue("action")
	operator := authz.User(r)
	var (
		output string
		meta   map[string]any
	)
	switch action {
	case actionCacheClear:
		form, err := r.Validate[RunForm]()
		if err != nil {
			return web.Fail(err)
		}
		name, err := tenancy.FlushCache(r, form.Store)
		if err != nil {
			return web.Fail(err)
		}
		output = fmt.Sprintf("Cache store `%s` cleared.", name)
		meta = map[string]any{"action": action, "store": name}
	case actionQueueRestart:
		if err := tenancy.SignalQueueRestart(r); err != nil {
			return web.Fail(err)
		}
		output = "Restart signal sent."
		meta = map[string]any{"action": action}
	default:
		return web.Abort(404)
	}

	seclog.FromRequest(r, "platform.ops.run", &operator.ID, operator.Email, meta)
	inertia.Flash(r, "status", output)
	return web.Redirect("/platform/ops")
}

func migrationRows(r *web.Request) ([]migrationRow, error) {
	statuses, err := (db.Migrator{
		DB:         db.From(tenancy.Platform(r)),
		Migrations: migrations.All(),
	}).Status(r)
	if err != nil {
		return nil, err
	}
	rows := make([]migrationRow, 0, len(statuses))
	for _, status := range statuses {
		rows = append(rows, migrationRow{
			Name:    status.Name,
			Batch:   status.Batch,
			Pending: status.Batch == 0,
		})
	}
	return rows, nil
}
