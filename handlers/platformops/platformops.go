// Package platformops exposes a small allowlist of safe platform maintenance
// actions (clear cache, restart queues), a read-only migration status list and
// the system check.
package platformops

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authz"
	"app/database/migrations"
	"app/internal/i18n"
	"app/internal/selfcheck"
	"app/internal/tenancy"
	"app/models"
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
	Action  string    `json:"action"`
	Store   string    `json:"store"`
	Success *bool     `json:"success"`
	Output  i18n.Text `json:"output"`
	Error   string    `json:"error"`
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
		"self_check":  lastSelfCheck(r),
	})
}

// SelfCheck runs the system check and keeps its report for the operator's
// next page load. It sends one probe job but changes no platform state, so it
// isn't an allowlisted ops action.
func SelfCheck(r *web.Request) *web.Response {
	report := selfCheckReport{RanAt: date.Now(r), Results: selfcheck.Run(r)}
	if err := tenancy.Cache(r).Put(r, selfCheckKey(r), report, selfCheckTTL); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "ops.system_check_done")
	return web.Redirect("/platform/ops?tab=checks")
}

type selfCheckReport struct {
	RanAt   time.Time          `json:"ran_at"`
	Results []selfcheck.Result `json:"results"`
}

const selfCheckTTL = 30 * time.Minute

func selfCheckKey(r *web.Request) string {
	return fmt.Sprintf("self-check:%d", authz.User(r).ID)
}

// checkRow is a stored check result in the reader's language.
type checkRow struct {
	Group      string `json:"group"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	Note       string `json:"note,omitempty"`
	Error      string `json:"error,omitempty"`
	DurationMs int64  `json:"duration_ms"`
}

type selfCheckView struct {
	RanAt   time.Time  `json:"ran_at"`
	Results []checkRow `json:"results"`
}

func lastSelfCheck(r *web.Request) *selfCheckView {
	report, ok, err := tenancy.Cache(r).Get[selfCheckReport](r, selfCheckKey(r))
	if err != nil {
		slog.WarnContext(r, "Could not read last system check from cache.", "error", err)
		return nil
	}
	if !ok {
		return nil
	}
	loc := i18n.LocaleOf(r)
	view := selfCheckView{RanAt: report.RanAt, Results: make([]checkRow, len(report.Results))}
	for i, res := range report.Results {
		view.Results[i] = checkRow{
			Group: res.Group, Name: res.Name, Status: res.Status,
			Note: res.Note.In(loc), Error: res.Error.In(loc), DurationMs: res.DurationMs,
		}
	}
	return &view
}

// Run performs one allowlisted mutating action and records its output in security logs.
func Run(r *web.Request) *web.Response {
	action := r.PathValue("action")
	operator := authz.User(r)
	var (
		done   []string // catalog key, then fill pairs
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
			done = []string{"ops.cache_cleared", "store", name}
		}
	case actionQueueRestart:
		if err := tenancy.SignalQueueRestart(r); err != nil {
			runErr = err
		} else {
			done = []string{"ops.restart_sent"}
		}
	default:
		return web.Abort(404)
	}

	if runErr != nil {
		meta["success"] = false
		meta["error"] = runErr.Error()
		seclog.FromRequest(r, models.SecPlatformOpsRun, &operator.ID, operator.Email, meta)
		i18n.Flash(r, "error", "ops.action_failed", "detail", runErr.Error())
		return web.Redirect("/platform/ops")
	}

	meta["success"] = true
	meta["output"] = i18n.Key(done[0], done[1:]...)
	seclog.FromRequest(r, models.SecPlatformOpsRun, &operator.ID, operator.Email, meta)
	i18n.Flash(r, "status", done[0], done[1:]...)
	return web.Redirect("/platform/ops")
}

func recentRuns(r *web.Request) ([]runRow, error) {
	logs, err := model.Query[models.SecurityLog]().
		Where("event", "=", models.SecPlatformOpsRun).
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
				row.Output = m.Output.In(i18n.LocaleOf(r))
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
