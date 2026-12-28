package platformops

import (
	"log/slog"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/actions/servers"
	"app/models"
)

type processRow struct {
	models.ServerProcess
	Online bool `json:"online"`
}

type alertRow struct {
	ID        int64     `json:"id"`
	Problem   string    `json:"problem"`
	StartedAt time.Time `json:"started_at"`
}

type serversView struct {
	Enabled   bool         `json:"enabled"`
	Processes []processRow `json:"processes"`
	Alerts    []alertRow   `json:"alerts"`
	// Queues is null when the queue can't be reached.
	Queues     []servers.QueueState `json:"queues"`
	FailedJobs int64                `json:"failed_jobs"`
}

func serverStatus(r *web.Request) (serversView, error) {
	view := serversView{Processes: []processRow{}, Alerts: []alertRow{}, Queues: []servers.QueueState{}}
	on, err := servers.Enabled(r)
	if err != nil || !on {
		return view, err
	}
	view.Enabled = true

	processes, err := servers.Processes(r)
	if err != nil {
		return view, err
	}
	for _, p := range processes {
		view.Processes = append(view.Processes, processRow{ServerProcess: p, Online: servers.Online(r, p)})
	}
	alerts, err := servers.Alerts(r)
	if err != nil {
		return view, err
	}
	for _, alert := range alerts {
		// Too new to report, such as a scheduler yet to run its first minute.
		if alert.NotifiedAt == nil {
			continue
		}
		view.Alerts = append(view.Alerts, alertRow{ID: alert.ID, Problem: alert.Problem.In(r), StartedAt: alert.StartedAt})
	}
	if view.Queues, err = servers.Queues(r, processes); err != nil {
		slog.WarnContext(r, "Could not read the queue backlog.", "error", err)
	}
	view.FailedJobs, err = db.SelectOne[int64](r, "select count(*) from failed_jobs")
	return view, err
}
