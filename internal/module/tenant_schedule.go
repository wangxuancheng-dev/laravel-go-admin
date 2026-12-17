package module

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.laravel.com/schedule"
)

// TenantSchedule is a per-tenant timed job modules register. The platform
// schedule fans it out through the fast/tenant queues; Every sets the cadence.
type TenantSchedule struct {
	Name        string
	Expression  string
	Description string
	Every       func(*schedule.Task) *schedule.Task
	Run         func(ctx context.Context) error
	// Queue names the worker queue; empty means "fast". Use "tenant" for
	// minute-plus work so short tasks are not blocked.
	Queue string
	// Timeout caps one Run attempt. Zero picks a default from Queue.
	Timeout time.Duration
	// LockTTL is used when SkipIfBusy is true; zero uses Timeout.
	LockTTL time.Duration
	// SkipIfBusy, when nil or true, skips a beat if the same tenant+name is
	// still running. Set to false to allow overlapping runs.
	SkipIfBusy *bool
}

// TenantSchedules returns every registered module's tenant schedules.
func TenantSchedules() []TenantSchedule {
	var all []TenantSchedule
	for _, m := range registered {
		all = append(all, m.TenantSchedules...)
	}
	return all
}

// TenantScheduleByName finds a registered tenant schedule by its unique name.
func TenantScheduleByName(name string) (TenantSchedule, bool) {
	for _, s := range TenantSchedules() {
		if s.Name == name {
			return s, true
		}
	}
	return TenantSchedule{}, false
}

// CheckTenantSchedules requires every TenantSchedule name to be unique, not to
// collide with Module.Schedule names, and to declare Every and Run.
func CheckTenantSchedules(schedules []TenantSchedule) error {
	seen := map[string]struct{}{}
	for _, s := range Schedule() {
		seen[s.Name] = struct{}{}
	}
	var errs []error
	for _, s := range schedules {
		if s.Name == "" {
			errs = append(errs, fmt.Errorf("module: TenantSchedule is missing Name"))
			continue
		}
		if s.Every == nil {
			errs = append(errs, fmt.Errorf("module: TenantSchedule %q is missing Every", s.Name))
		}
		if s.Run == nil {
			errs = append(errs, fmt.Errorf("module: TenantSchedule %q is missing Run", s.Name))
		}
		if _, ok := seen[s.Name]; ok {
			errs = append(errs, fmt.Errorf("module: TenantSchedule %q collides with another schedule name", s.Name))
		}
		seen[s.Name] = struct{}{}
	}
	return errors.Join(errs...)
}

// ResolvedQueue is the worker queue for this schedule.
func (s TenantSchedule) ResolvedQueue() string {
	if s.Queue != "" {
		return s.Queue
	}
	return "fast"
}

// ResolvedTimeout is the per-attempt timeout.
func (s TenantSchedule) ResolvedTimeout() time.Duration {
	if s.Timeout > 0 {
		return s.Timeout
	}
	if s.ResolvedQueue() == "tenant" {
		return 3 * time.Minute
	}
	return time.Minute
}

// ResolvedLockTTL is how long a busy lock is held.
func (s TenantSchedule) ResolvedLockTTL() time.Duration {
	if s.LockTTL > 0 {
		return s.LockTTL
	}
	return s.ResolvedTimeout()
}

// ShouldSkipIfBusy reports whether overlapping runs for the same tenant are refused.
func (s TenantSchedule) ShouldSkipIfBusy() bool {
	if s.SkipIfBusy == nil {
		return true
	}
	return *s.SkipIfBusy
}

// Bool returns a pointer for TenantSchedule.SkipIfBusy.
func Bool(v bool) *bool { return &v }
