package workflows

import (
	"context"
	"log/slog"
	"time"

	"go.laravel.com/workflow"
)

// DemoPing is a tiny durable-workflow sample: log, sleep, log again.
// Use it to try Sleep across worker restarts without a multi-day business flow.
type DemoPing struct {
	Message      string `json:"message"`
	SleepSeconds int    `json:"sleep_seconds"`
}

func (DemoPing) WorkflowName() string { return "demo.ping" }

func (d DemoPing) Handle(run *workflow.Run) (string, error) {
	if err := run.Do("record start", d.recordStart); err != nil {
		return "", err
	}

	run.SetAttribute("phase", "sleeping")
	if err := run.Sleep(d.sleep()); err != nil {
		return "", err
	}

	run.SetAttribute("phase", "done")
	if err := run.Do("record finish", d.recordFinish); err != nil {
		return "", err
	}

	return d.Message, nil
}

func (d DemoPing) sleep() time.Duration {
	seconds := d.SleepSeconds
	if seconds <= 0 {
		seconds = 5
	}
	return time.Duration(seconds) * time.Second
}

func (d DemoPing) recordStart(ctx context.Context) error {
	slog.InfoContext(ctx, "demo.ping started", "message", d.Message)
	return nil
}

func (d DemoPing) recordFinish(ctx context.Context) error {
	slog.InfoContext(ctx, "demo.ping finished", "message", d.Message)
	return nil
}
