package module

import (
	"context"

	"go.laravel.com/schedule"
)

const (
	// TaskScopePlatform is work on the platform database or shared storage.
	TaskScopePlatform = "platform"
	// TaskScopeTenants is work that fans out to ready tenant workspaces.
	TaskScopeTenants = "tenants"
)

// ScheduledTask is a cron entry the platform console lists and can run by hand.
// Modules declare these on Module.Schedule instead of editing commands/schedule.go.
type ScheduledTask struct {
	Name string
	// Expression describes the frequency for operators, such as "Daily at 03:00".
	Expression string
	// Description is a short operator-facing summary of what the task does.
	Description string
	// Scope is TaskScopePlatform or TaskScopeTenants for the console grouping.
	Scope string
	Run   func(context.Context) error
	// Every attaches the schedule frequency (Daily, Hourly, DailyAt, …).
	Every func(*schedule.Task) *schedule.Task
}

// Schedule returns every registered module's scheduled tasks in register order.
func Schedule() []ScheduledTask {
	var all []ScheduledTask
	for _, m := range registered {
		all = append(all, m.Schedule...)
	}
	return all
}
