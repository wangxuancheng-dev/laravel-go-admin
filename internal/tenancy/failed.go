package tenancy

import (
	"context"
	"encoding/json"

	"go.laravel.com/queue"
)

// OwnsFailedJob reports whether the console serving ctx may see job. Every
// tenant shares the failed job store, so a tenant console sees only the jobs
// its tenant dispatched and the platform console only the untenanted ones.
func OwnsFailedJob(ctx context.Context, job queue.FailedJob) bool {
	if !Enabled(ctx) {
		return true
	}
	var payload struct {
		Hidden map[string]json.RawMessage `json:"hidden_context"`
	}
	_ = json.Unmarshal(job.Payload, &payload)
	raw, tagged := payload.Hidden[tenantKey]
	if tenant := From(ctx).Tenant; tenant != nil {
		var id int64
		return tagged && json.Unmarshal(raw, &id) == nil && id == tenant.ID
	}
	return !tagged
}
