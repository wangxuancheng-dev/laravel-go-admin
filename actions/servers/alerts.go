package servers

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/actions"
	"app/internal/health"
	"app/internal/i18n"
	"app/models"
	"app/notifications"
)

const (
	// A problem must last this long before anyone hears of it, so a restart or
	// a deployment passes unnoticed.
	alertAfter = 2 * time.Minute
	// The same limits as docker/observability/alerts.yml.
	backlogLimit      = 100
	backlogAlertAfter = 5 * time.Minute

	diskLimitPercent = 90

	memoryLimitPercent = 90
	memoryAlertAfter   = 5 * time.Minute

	// Alert keys. Those ending in a colon are followed by a process's identity
	// or a host.
	offlineKey = "offline:"
	diskKey    = "disk:"
	memoryKey  = "memory:"
	workersKey = "workers"
	backlogKey = "backlog"
)

type problem struct {
	key   string
	text  i18n.Text
	after time.Duration
}

// QueueState is one queue's backlog and whether an online worker takes its jobs.
type QueueState struct {
	Name     string `json:"name"`
	Pending  int64  `json:"pending"`
	Delayed  int64  `json:"delayed"`
	Reserved int64  `json:"reserved"`
	Worked   bool   `json:"worked"`
}

// Queues reports the app's queues; none for a driver that needs no worker.
func Queues(ctx context.Context, processes []models.ServerProcess) ([]QueueState, error) {
	var worked []string
	for _, p := range processes {
		if p.Role == models.ServerWorker && Online(ctx, p) {
			worked = append(worked, strings.Split(p.Queues, ",")...)
		}
	}
	cfg := config.From(ctx).Queue
	states := []QueueState{}
	for _, name := range health.QueueNames {
		sizes, ok, err := queue.From(ctx).Sizes(ctx, cfg.Default, name)
		if err != nil {
			return nil, err
		}
		if !ok {
			return states, nil
		}
		if name == "" {
			name = cfg.Connections[cfg.Default].Queue
		}
		states = append(states, QueueState{
			Name: name, Pending: sizes.Pending, Delayed: sizes.Delayed, Reserved: sizes.Reserved,
			Worked: slices.Contains(worked, name),
		})
	}
	return states, nil
}

// Alerts lists the problems the monitor sees now, oldest first.
func Alerts(ctx context.Context) ([]models.ServerAlert, error) {
	return model.Query[models.ServerAlert]().OrderBy("id").Get(ctx)
}

// Check records the problems it finds and tells the operators, once when one
// has lasted and once when it's over. Every process checks, so no single
// server's failure silences the monitor; whichever changes an alert's row first
// sends its notice.
func Check(ctx context.Context) error {
	return whenEnabled(ctx, func(ctx context.Context) error {
		now := date.Now(ctx)
		if _, err := db.Table("server_processes").Where("seen_at", "<", now.Add(-forgetAfter)).Delete(ctx); err != nil {
			return err
		}
		processes, err := Processes(ctx)
		if err != nil {
			return err
		}
		alerts, err := Alerts(ctx)
		if err != nil {
			return err
		}
		open := make(map[string]models.ServerAlert, len(alerts))
		for _, alert := range alerts {
			open[alert.Key] = alert
		}

		found, queueRead := problems(ctx, processes)
		if !queueRead {
			// Nobody knows whether these are over.
			delete(open, workersKey)
			delete(open, backlogKey)
		}
		var errs []error
		for _, p := range found {
			alert, known := open[p.key]
			delete(open, p.key)
			if known && alert.Problem.String() != p.text.String() {
				// Such as other queues now, or a fuller disk.
				_, err := db.Table("server_alerts").WhereEq("id", alert.ID).Update(ctx, db.Values{"problem": p.text})
				errs = append(errs, err)
			}
			switch {
			case !known:
				_, err := db.Table("server_alerts").InsertOrIgnore(ctx, db.Values{"key": p.key, "problem": p.text, "started_at": now})
				errs = append(errs, err)
			case alert.NotifiedAt == nil && now.Sub(alert.StartedAt) >= p.after:
				n, err := db.Table("server_alerts").WhereEq("id", alert.ID).WhereNull("notified_at").
					Update(ctx, db.Values{"notified_at": now})
				errs = append(errs, err)
				if n > 0 {
					errs = append(errs, notify(ctx, i18n.Key("Server problem"), p.text))
				}
			}
		}
		for _, alert := range open {
			n, err := db.Table("server_alerts").WhereEq("id", alert.ID).Delete(ctx)
			errs = append(errs, err)
			if n > 0 && alert.NotifiedAt != nil && recovered(ctx, alert, processes) {
				errs = append(errs, notify(ctx, i18n.Key("Server problem resolved"), alert.Problem))
			}
		}
		return errors.Join(errs...)
	})
}

// recovered is false for an alert that ended because its process or server is
// no longer heard from, such as one whose full disk brought it down.
func recovered(ctx context.Context, alert models.ServerAlert, processes []models.ServerProcess) bool {
	kind, of, found := strings.Cut(alert.Key, ":")
	if !found {
		return true
	}
	return slices.ContainsFunc(processes, func(p models.ServerProcess) bool {
		about := p.Host
		if kind+":" == offlineKey {
			about = p.Identity
		}
		return about == of && Online(ctx, p)
	})
}

// problems lists what is wrong now; queueRead is false when the queue couldn't
// be read, so its workers and backlog are unknown.
func problems(ctx context.Context, processes []models.ServerProcess) (found []problem, queueRead bool) {
	online := map[string]bool{}
	disks, memories := map[string]int64{}, map[string]int64{}
	for _, p := range processes {
		if Online(ctx, p) {
			online[p.Role] = true
			if p.DiskTotal > 0 {
				disks[p.Host] = max(disks[p.Host], p.DiskUsed*100/p.DiskTotal)
			}
			if p.MemoryTotal > 0 {
				memories[p.Host] = max(memories[p.Host], p.MemoryUsed*100/p.MemoryTotal)
			}
			continue
		}
		// The scheduler can't take itself off the list when it stops, so only
		// having none at all counts.
		if p.Role != models.ServerScheduler {
			found = append(found, problem{offlineKey + p.Identity, offlineText(p), alertAfter})
		}
	}
	for host, percent := range disks {
		if percent >= diskLimitPercent {
			found = append(found, problem{diskKey + host, i18n.Key("The disk of server :host is :percent% full", "host", host, "percent", strconv.FormatInt(percent, 10)), alertAfter})
		}
	}
	for host, percent := range memories {
		if percent >= memoryLimitPercent {
			found = append(found, problem{memoryKey + host, i18n.Key("Server :host uses :percent% of its memory", "host", host, "percent", strconv.FormatInt(percent, 10)), memoryAlertAfter})
		}
	}
	if !online[models.ServerWeb] {
		found = append(found, problem{"web", i18n.Key("No web server is running"), alertAfter})
	}
	if !online[models.ServerScheduler] {
		found = append(found, problem{"scheduler", i18n.Key("The scheduler isn't running, so scheduled tasks don't run"), alertAfter})
	}

	queues, err := Queues(ctx, processes)
	if err != nil {
		slog.WarnContext(ctx, "Could not read the queue backlog.", "error", err)
		return append(found, problem{"queue", i18n.Key("The queue can't be reached"), alertAfter}), false
	}
	var idle, behind []string
	for _, q := range queues {
		if !q.Worked {
			idle = append(idle, q.Name)
		}
		if q.Pending > backlogLimit {
			behind = append(behind, fmt.Sprintf("%s (%d)", q.Name, q.Pending))
		}
	}
	if len(idle) > 0 {
		found = append(found, problem{workersKey, i18n.Key("No worker takes jobs from these queues: :queues", "queues", strings.Join(idle, ", ")), alertAfter})
	}
	if len(behind) > 0 {
		found = append(found, problem{backlogKey, i18n.Key("Jobs are piling up: :queues", "queues", strings.Join(behind, ", ")), backlogAlertAfter})
	}
	return found, true
}

func offlineText(p models.ServerProcess) i18n.Text {
	if p.Role == models.ServerWorker {
		return i18n.Key("The queue worker on server :host (:queues) stopped reporting", "host", p.Host, "queues", p.Queues)
	}
	return i18n.Key("The web process on server :host stopped reporting", "host", p.Host)
}

// notify skips the queue: its workers may be what stopped.
func notify(ctx context.Context, title, problem i18n.Text) error {
	ctx = actions.WithoutQueue(ctx)
	err := actions.NotifyUsersWith(ctx, "platform.tenants.manage", notifications.Notice{
		Type: models.NotifyServerProblem, Title: title, Body: problem, Href: "/ops?tab=servers",
	})
	actions.NotifyOperatorsGroup(ctx, models.NotifyServerProblem, title, problem)
	return err
}
