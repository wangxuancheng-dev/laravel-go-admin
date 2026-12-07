// Package health answers whether the app can serve traffic: the database, the
// queue and the file disk it depends on (GET /readyz).
package health

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/queue"

	"app/internal/tenancy"
)

// QueueNames are the queues the app dispatches to; the empty name is the
// connection's default queue.
var QueueNames = []string{"", "slow"}

const timeout = 5 * time.Second

// Check is one dependency's outcome. A failure's cause goes to the log, not the
// response, since the probe is public.
type Check struct {
	Status string `json:"status"`
	Note   string `json:"note,omitempty"`
}

// Report is the result of every check.
type Report struct {
	Status string           `json:"status"`
	Checks map[string]Check `json:"checks"`
}

// Ready runs every check and reports whether all passed.
func Ready(ctx context.Context) (Report, bool) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	report := Report{Status: "ok", Checks: map[string]Check{}}
	for _, c := range []struct {
		name string
		run  func(context.Context) (note string, err error)
	}{
		{"database", checkDatabase},
		{"queue", checkQueue},
		{"storage", checkStorage},
	} {
		note, err := c.run(ctx)
		if err != nil {
			slog.WarnContext(ctx, "Readiness check failed.", "check", c.name, "error", err)
			report.Status = "unavailable"
			report.Checks[c.name] = Check{Status: "failed"}
			continue
		}
		report.Checks[c.name] = Check{Status: "ok", Note: note}
	}
	return report, report.Status == "ok"
}

// checkDatabase queries the default connection, which is the platform's
// database whether or not tenancy is on.
func checkDatabase(ctx context.Context) (string, error) {
	_, err := db.SelectOne[int64](tenancy.Platform(ctx), "select 1")
	return "", err
}

func checkQueue(ctx context.Context) (string, error) {
	connection := config.From(ctx).Queue.Default
	for _, name := range QueueNames {
		_, ok, err := queue.From(ctx).Sizes(ctx, connection, name)
		if err != nil {
			return "", err
		}
		if !ok {
			// The sync and discard drivers have no backlog to report.
			return connection + " driver has no backlog", nil
		}
	}
	return "", nil
}

// checkStorage writes, reads and deletes a probe object on the shared private
// disk. Each call uses its own key, so replicas probing together can't collide.
func checkStorage(ctx context.Context) (string, error) {
	disk := tenancy.SharedPrivateDisk()
	key := tenancy.FilePath(ctx, ".health/"+uuid.NewString())
	payload := []byte("ok")

	if err := disk.Put(ctx, key, payload); err != nil {
		return "", fmt.Errorf("put: %w", err)
	}
	got, err := disk.Get(ctx, key)
	if err != nil {
		_ = disk.Delete(ctx, key)
		return "", fmt.Errorf("get: %w", err)
	}
	if string(got) != string(payload) {
		_ = disk.Delete(ctx, key)
		return "", errors.New("probe payload mismatch")
	}
	if err := disk.Delete(ctx, key); err != nil {
		return "", fmt.Errorf("delete: %w", err)
	}
	return "", nil
}
