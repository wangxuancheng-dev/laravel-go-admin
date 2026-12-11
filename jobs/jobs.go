// Package jobs holds queued jobs. Every job embeds tenancy.Job (tenant that
// dispatched it), tenancy.PlatformJob, or tenancy.ConsoleJob (whichever
// console dispatched it); bootstrap refuses to start otherwise.
package jobs

import (
	"context"
	"time"

	"app/internal/tenancy"
	"app/modules/media"
	"app/oplog"
	"app/seclog"
)

var All = []any{
	PruneOperationLogs{},
	PruneSecurityLogs{},
	RunTenantOperation{},
	DeliverWebhook{},
	ExportOperationLogs{},
	ExportSecurityLogs{},
	ImportUsers{},
	media.MakeSizes{},
	WorkerProbe{},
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

// PruneSecurityLogs deletes a tenant's security audit logs older than Days.
type PruneSecurityLogs struct {
	tenancy.Job
	Days int `json:"days"`
}

func (j PruneSecurityLogs) Handle(ctx context.Context) error {
	_, err := seclog.Prune(ctx, time.Duration(j.Days)*24*time.Hour)
	return err
}
