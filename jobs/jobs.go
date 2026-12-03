// Package jobs holds queued jobs. Every job embeds tenancy.Job (runs on the
// tenant that dispatched it) or tenancy.PlatformJob; bootstrap refuses to
// start otherwise.
package jobs

import (
	"context"
	"time"

	"app/internal/tenancy"
	"app/oplog"
)

var All = []any{
	PruneOperationLogs{},
	RunTenantOperation{},
	DeliverWebhook{},
	ExportOperationLogs{},
}

// PruneOperationLogs deletes a tenant's operation logs older than Days.
type PruneOperationLogs struct {
	tenancy.Job
	Days int `json:"days"`
}

func (j PruneOperationLogs) Handle(ctx context.Context) error {
	_, err := oplog.Prune(ctx, time.Duration(j.Days)*24*time.Hour)
	return err
}
