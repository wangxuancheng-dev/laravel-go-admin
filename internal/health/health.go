// Package health answers whether the app can serve traffic: the database, the
// queue and the file disk it depends on (GET /readyz).
package health

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/google/uuid"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/queue"
	"go.laravel.com/redis"

	"app/internal/tenancy"
)

// QueueNames are the queues the app dispatches to; the empty name is the
// connection's default queue.
var QueueNames = []string{"", "fast", "tenant", "slow"}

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
		{"database", CheckDatabase},
		{"redis", CheckRedis},
		{"queue", CheckQueue},
		{"storage", CheckStorage},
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

// CheckDatabase queries the default connection, which is the platform's
// database whether or not tenancy is on.
func CheckDatabase(ctx context.Context) (string, error) {
	_, err := db.SelectOne[int64](tenancy.Platform(ctx), "select 1")
	return "", err
}

// RedisConnections names the Redis connections that the cache, session and
// queue drivers use. Redis is only probed when one of them relies on it.
func RedisConnections(cfg *config.Config) []string {
	var names []string
	if cfg.Cache.Store == "redis" {
		names = append(names, cmp.Or(cfg.Cache.RedisConnection, "cache"))
	}
	if cfg.Session.Driver == "redis" {
		names = append(names, cmp.Or(cfg.Session.Connection, "default"))
	}
	if q, ok := cfg.Queue.Connections[cfg.Queue.Default]; ok && q.Driver == "redis" {
		names = append(names, cmp.Or(q.Connection, "default"))
	}
	slices.Sort(names)
	return slices.Compact(names)
}

func CheckRedis(ctx context.Context) (string, error) {
	names := RedisConnections(config.From(ctx))
	if len(names) == 0 {
		return "not used", nil
	}
	for _, name := range names {
		client, err := redis.Manager(ctx).Client(name)
		if err != nil {
			return "", err
		}
		if err := client.Ping(ctx).Err(); err != nil {
			return "", fmt.Errorf("%s: %w", name, err)
		}
	}
	return "", nil
}

func CheckQueue(ctx context.Context) (string, error) {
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

// CheckStorage writes, reads and deletes a probe object on the shared private
// disk. Each call uses its own key, so replicas probing together can't collide.
func CheckStorage(ctx context.Context) (string, error) {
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
