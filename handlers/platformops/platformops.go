// Package platformops exposes a small allowlist of safe platform maintenance
// actions (clear cache, restart queues) and a read-only migration status list.
package platformops

import (
	"encoding/json"
	"fmt"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authz"
	"app/database/migrations"
	"app/internal/tenancy"
	"app/models"
	"app/seclog"
)

const (
	actionCacheClear   = "cache_clear"
	actionQueueRestart = "queue_restart"
	opsEvent           = "platform.ops.run"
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

type runRow struct {
	ID           int64     `json:"id"`
	Action       string    `json:"action"`
	Store        string    `json:"store,omitempty"`
	Success      bool      `json:"success"`
	Output       string    `json:"output,omitempty"`
	Error        string    `json:"error,omitempty"`
	OperatorName string    `json:"operator_name,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

type runMeta struct {
	Action  string `json:"action"`
	Store   string `json:"store"`
	Success *bool  `json:"success"`
	Output  string `json:"output"`
	Error   string `json:"error"`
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
	runs, err := recentRuns(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("platform/ops/Index", inertia.Props{
		"actions": []actionDef{
			{
				ID:          actionCacheClear,
				Title:       "Clear cache",
				Description: "Clears the cache store shared by all tenants and the platform (same as cache:clear). Password reset and impersonation links stop working, rate-limit and today's API counters reset to zero, and requests are slower for a few minutes.",
				HasStore:    true,
			},
			{
				ID:          actionQueueRestart,
				Title:       "Restart queues",
				Description: "Signals queue workers to restart after their current job (same as queue:restart).",
			},
		},
		"cache_store": cfg.Store,
		"runs":        runs,
		"migrations":  rows,
	})
}

// Run performs one allowlisted mutating action and records its output in security logs.
func Run(r *web.Request) *web.Response {
	action := r.PathValue("action")
	operator := authz.User(r)
	var (
		output string
		runErr error
		meta   = map[string]any{"action": action}
	)
	switch action {
	case actionCacheClear:
		form, err := r.Validate[RunForm]()
		if err != nil {
			return web.Fail(err)
		}
		name, err := tenancy.FlushCache(r, form.Store)
		if name != "" {
			meta["store"] = name
		}
		if err != nil {
			runErr = err
		} else {
			output = fmt.Sprintf("Cache store `%s` cleared.", name)
		}
	case actionQueueRestart:
		if err := tenancy.SignalQueueRestart(r); err != nil {
			runErr = err
		} else {
			output = "Restart signal sent."
		}
	default:
		return web.Abort(404)
	}

	if runErr != nil {
		meta["success"] = false
		meta["error"] = runErr.Error()
		seclog.FromRequest(r, opsEvent, &operator.ID, operator.Email, meta)
		inertia.Flash(r, "error", runErr.Error())
		return web.Redirect("/platform/ops")
	}

	meta["success"] = true
	meta["output"] = output
	seclog.FromRequest(r, opsEvent, &operator.ID, operator.Email, meta)
	inertia.Flash(r, "status", output)
	return web.Redirect("/platform/ops")
}

func recentRuns(r *web.Request) ([]runRow, error) {
	logs, err := model.Query[models.SecurityLog]().
		Where("event", "=", opsEvent).
		With("user").
		OrderByDesc("id").
		Limit(20).
		Get(tenancy.Platform(r))
	if err != nil {
		return nil, err
	}
	rows := make([]runRow, 0, len(logs))
	for _, entry := range logs {
		row := runRow{
			ID:        entry.ID,
			Success:   true,
			CreatedAt: entry.CreatedAt,
		}
		if entry.User != nil {
			row.OperatorName = entry.User.Name
		} else if entry.Email != nil {
			row.OperatorName = *entry.Email
		}
		if entry.Meta != nil && *entry.Meta != "" {
			var m runMeta
			if json.Unmarshal([]byte(*entry.Meta), &m) == nil {
				row.Action = m.Action
				row.Store = m.Store
				row.Output = m.Output
				row.Error = m.Error
				if m.Success != nil {
					row.Success = *m.Success
				}
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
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
