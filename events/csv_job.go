package events

import (
	"context"
	"fmt"

	"go.laravel.com/broadcast"

	"app/internal/module"
	"app/internal/tenancy"
)

const (
	CsvJobScopeExport = "export"
	CsvJobScopeImport = "import"
)

// CsvJobUpdated is broadcast when a queued CSV export or import changes
// status. Jobs publish it with Publish so a missing Reverb server never fails
// the CSV work. Listen with Inertia live props or Echo on CsvJobsChannel.
type CsvJobUpdated struct {
	// Channel is the private channel name (no private- prefix). Set via
	// NewCsvJobUpdated; BroadcastOn uses it.
	Channel string `json:"-"`

	Scope     string `json:"scope"`
	ID        int64  `json:"id"`
	Kind      string `json:"kind"`
	Status    string `json:"status"`
	Rows      int64  `json:"rows"`
	Failed    int64  `json:"failed,omitempty"`
	Processed int64  `json:"processed,omitempty"`
	Error     string `json:"error,omitempty"`
}

func (e CsvJobUpdated) BroadcastOn() []broadcast.Channel {
	if e.Channel == "" {
		return nil
	}
	return []broadcast.Channel{broadcast.Private(e.Channel)}
}

func (CsvJobUpdated) BroadcastAs() string { return "csv-job.updated" }

// CsvJobsChannelName is the private channel for one user's CSV jobs on ctx's
// console (platform, tenant id, or single-DB users.{id}).
func CsvJobsChannelName(ctx context.Context, userID int64) string {
	state := tenancy.From(ctx)
	if state.Scope == module.Platform {
		return fmt.Sprintf("platform.users.%d.csv-jobs", userID)
	}
	if state.Tenant != nil {
		return fmt.Sprintf("tenants.%d.users.%d.csv-jobs", state.Tenant.ID, userID)
	}
	return fmt.Sprintf("users.%d.csv-jobs", userID)
}

// CsvJobsChannel returns the private channel for LiveOn / BroadcastOn.
func CsvJobsChannel(ctx context.Context, userID int64) broadcast.Channel {
	return broadcast.Private(CsvJobsChannelName(ctx, userID))
}

// NewCsvJobUpdated builds an update for userID on ctx's console channel.
func NewCsvJobUpdated(ctx context.Context, userID int64, update CsvJobUpdated) CsvJobUpdated {
	update.Channel = CsvJobsChannelName(ctx, userID)
	return update
}
