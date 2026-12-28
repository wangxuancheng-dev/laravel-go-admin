// Package servers is the platform's server monitor: every process of the app
// reports itself to the platform database, and any of them can tell when
// another stopped or a queue has nobody working it.
package servers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"runtime/debug"
	"strings"
	"time"

	"github.com/google/uuid"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/tenancy"
	"app/models"
	"app/modules/settings"
)

// KeyEnabled is the platform setting that turns the monitor on ("1").
const KeyEnabled = "server_monitor"

const (
	every = 30 * time.Second
	// A web or worker process silent for this long is offline.
	offlineAfter = 90 * time.Second
	// The scheduler reports once a minute.
	schedulerOfflineAfter = 3 * time.Minute
	// A process silent for this long is forgotten: its server was retired.
	forgetAfter = 24 * time.Hour
)

var (
	instance  = uuid.NewString()
	startedAt = time.Now()
)

// Ticks run in every web and worker process. Checking is apart from reporting,
// so a slow mail server can't hold up a report. The scheduler runs no ticks:
// commands.Schedule calls ReportScheduler.
var Ticks = []laravel.Tick{
	{Name: "server-report", Every: every, Immediately: true, Run: reportHost},
	{Name: "server-check", Every: every, Run: Check},
	// Only its run on shutdown matters: a stopped process isn't an offline one.
	{Name: "server-leave", Every: 10 * 365 * 24 * time.Hour, RunOnShutdown: true, Run: leave},
}

// Enabled reports whether operators turned the monitor on. ctx must be on the
// platform database.
func Enabled(ctx context.Context) (bool, error) {
	value, err := settings.Get(ctx, KeyEnabled, "")
	return value == "1", err
}

// SetEnabled turns the monitor on or off for every server, and drops the
// reports so far: old ones would read as servers gone offline.
func SetEnabled(ctx context.Context, on bool) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		for _, table := range []string{"server_processes", "server_alerts"} {
			if _, err := db.Table(table).Delete(ctx); err != nil {
				return err
			}
		}
		value := ""
		if on {
			value = "1"
		}
		return settings.Put(ctx, KeyEnabled, value)
	})
}

// whenEnabled runs next on the platform database if the monitor is on.
func whenEnabled(ctx context.Context, next func(context.Context) error) error {
	if !tenancy.Enabled(ctx) {
		return nil // no platform console to show it in
	}
	return tenancy.BindPlatform(ctx, func(ctx context.Context) error {
		if on, err := Enabled(ctx); err != nil || !on {
			return err
		}
		return next(ctx)
	})
}

func reportHost(ctx context.Context) error {
	if host, _ := laravel.CurrentHost(ctx); host.IsWorker() {
		return Report(ctx, models.ServerWorker, host.Queues)
	}
	return Report(ctx, models.ServerWeb, nil)
}

// ReportScheduler reports the scheduler that runs it.
func ReportScheduler(ctx context.Context) error {
	return Report(ctx, models.ServerScheduler, nil)
}

// Report stores this process's state. Identical workers on one host share a
// row, which stays online while any of them runs.
func Report(ctx context.Context, role string, queues []string) error {
	return whenEnabled(ctx, func(ctx context.Context) error {
		host, err := os.Hostname()
		if err != nil {
			return err
		}
		names := strings.Join(queues, ",")
		identity := sha256.Sum256([]byte(host + "|" + role + "|" + names))
		usage := readUsage(ctx)
		row := db.Values{
			"identity": hex.EncodeToString(identity[:]), "instance": instance,
			"host": host, "role": role, "queues": names, "version": version(),
			"started_at": startedAt.UTC(), "seen_at": date.Now(ctx),
			"cpu_percent": usage.cpuPercent,
			"memory_used": usage.memoryUsed, "memory_total": usage.memoryTotal,
			"disk_used": usage.diskUsed, "disk_total": usage.diskTotal,
			"db_in_use": 0, "db_max": 0,
		}
		if pool := db.From(ctx).Pool(); pool != nil {
			stats := pool.Stats()
			row["db_in_use"], row["db_max"] = stats.InUse, stats.MaxOpenConnections
		}
		_, err = db.Table("server_processes").Upsert(ctx, []db.Values{row}, []string{"identity"}, nil)
		return err
	})
}

// leave takes a process that stops on purpose off the list, unless its
// replacement already took the row over.
func leave(ctx context.Context) error {
	return whenEnabled(ctx, func(ctx context.Context) error {
		_, err := db.Table("server_processes").WhereEq("instance", instance).Delete(ctx)
		return err
	})
}

// Processes lists every process that reported in the last day, by host.
func Processes(ctx context.Context) ([]models.ServerProcess, error) {
	return model.Query[models.ServerProcess]().
		Where("seen_at", ">=", date.Now(ctx).Add(-forgetAfter)).
		OrderBy("host").OrderBy("role").OrderBy("queues").Get(ctx)
}

// Online reports whether p reported recently enough.
func Online(ctx context.Context, p models.ServerProcess) bool {
	limit := offlineAfter
	if p.Role == models.ServerScheduler {
		limit = schedulerOfflineAfter
	}
	return date.Now(ctx).Sub(p.SeenAt) < limit
}

// version is the commit the binary was built from, or else the VERSION file
// (an image is built without the repository).
func version() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" && len(s.Value) >= 8 {
				return s.Value[:8]
			}
		}
	}
	raw, _ := os.ReadFile("VERSION")
	return strings.TrimSpace(string(raw))
}
