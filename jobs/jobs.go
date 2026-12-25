// Package jobs holds queued jobs. Every job embeds tenancy.Job (tenant that
// dispatched it), tenancy.PlatformJob, or tenancy.ConsoleJob (whichever
// console dispatched it); bootstrap refuses to start otherwise.
package jobs

import (
	"context"
	"time"

	"go.laravel.com/queue"

	"app/actions"
	"app/internal/tenancy"
	"app/oplog"
	"app/seclog"
)

// All lists app-owned jobs. Module jobs (media sizes, announcement broadcast, …)
// register through Module.Jobs and are merged in bootstrap.
var All = []any{
	PruneOperationLogs{},
	PruneSecurityLogs{},
	PruneNotifications{},
	PruneWebhookDeliveries{},
	RunTenantOperation{},
	DispatchTenantScheduleShard{},
	RunTenantSchedule{},
	DeliverWebhook{},
	ExportOperationLogs{},
	ExportSecurityLogs{},
	ImportUsers{},
	WorkerProbe{},
}

// PruneOperationLogs deletes a tenant's operation logs older than Days.
type PruneOperationLogs struct {
	tenancy.Job
	Days int `json:"days"`
}

func (PruneOperationLogs) JobOptions() queue.Options {
	return queue.Options{UniqueFor: 15 * time.Minute}
}

func (j PruneOperationLogs) UniqueID() string {
	return tenancy.UniqueKey(j.Tenant)
}

func (j PruneOperationLogs) Handle(ctx context.Context) error {
	_, err := oplog.Prune(ctx, time.Duration(j.Days)*24*time.Hour)
	return err
}

// PruneNotifications deletes a tenant's old notices.
type PruneNotifications struct {
	tenancy.Job
}

func (PruneNotifications) JobOptions() queue.Options {
	return queue.Options{UniqueFor: 15 * time.Minute}
}

func (j PruneNotifications) UniqueID() string {
	return tenancy.UniqueKey(j.Tenant)
}

func (PruneNotifications) Handle(ctx context.Context) error {
	_, err := actions.PruneNotifications(ctx)
	return err
}

// PruneWebhookDeliveries deletes a tenant's old webhook delivery attempts.
type PruneWebhookDeliveries struct {
	tenancy.Job
}

func (PruneWebhookDeliveries) JobOptions() queue.Options {
	return queue.Options{UniqueFor: 15 * time.Minute}
}

func (j PruneWebhookDeliveries) UniqueID() string {
	return tenancy.UniqueKey(j.Tenant)
}

func (PruneWebhookDeliveries) Handle(ctx context.Context) error {
	_, err := actions.PruneWebhookDeliveries(ctx)
	return err
}

// PruneSecurityLogs deletes a tenant's security audit logs older than Days.
type PruneSecurityLogs struct {
	tenancy.Job
	Days int `json:"days"`
}

func (PruneSecurityLogs) JobOptions() queue.Options {
	return queue.Options{UniqueFor: 15 * time.Minute}
}

func (j PruneSecurityLogs) UniqueID() string {
	return tenancy.UniqueKey(j.Tenant)
}

func (j PruneSecurityLogs) Handle(ctx context.Context) error {
	_, err := seclog.Prune(ctx, time.Duration(j.Days)*24*time.Hour)
	return err
}
