package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"go.laravel.com/queue"

	"app/internal/module"
	"app/internal/tenancy"
)

// DispatchTenantScheduleShard fans one shard of ready tenants into
// RunTenantSchedule jobs for TaskName.
type DispatchTenantScheduleShard struct {
	tenancy.PlatformJob
	TaskName string `json:"task_name"`
	Shard    int    `json:"shard"`
	Shards   int    `json:"shards"`
}

func (DispatchTenantScheduleShard) JobOptions() queue.Options {
	return queue.Options{Queue: "fast", Timeout: 2 * time.Minute, Tries: 1, UniqueFor: 10 * time.Minute}
}

func (j DispatchTenantScheduleShard) UniqueID() string {
	return tenancy.UniqueKey("platform", j.TaskName, strconv.Itoa(j.Shard))
}

func (j DispatchTenantScheduleShard) Handle(ctx context.Context) error {
	def, ok := module.TenantScheduleByName(j.TaskName)
	if !ok {
		return fmt.Errorf("jobs: unknown tenant schedule %q", j.TaskName)
	}
	opts := runOptions(def)
	return tenancy.EachTenantShard(ctx, j.Shard, j.Shards, func(ctx context.Context) error {
		_, err := tenancy.Dispatch(ctx, RunTenantSchedule{
			TaskName: j.TaskName,
			Queue:    opts.Queue,
			Timeout:  opts.Timeout.Nanoseconds(),
		})
		return err
	})
}

// RunTenantSchedule runs one registered TenantSchedule in the bound tenant.
type RunTenantSchedule struct {
	tenancy.Job
	TaskName string `json:"task_name"`
	Queue    string `json:"queue"`
	Timeout  int64  `json:"timeout_ns"`
}

func (j RunTenantSchedule) JobOptions() queue.Options {
	timeout := time.Duration(j.Timeout)
	if timeout <= 0 {
		timeout = time.Minute
	}
	queueName := j.Queue
	if queueName == "" {
		queueName = "fast"
	}
	opts := queue.Options{Queue: queueName, Timeout: timeout, Tries: 1}
	if def, ok := module.TenantScheduleByName(j.TaskName); ok && def.ShouldSkipIfBusy() {
		opts.UniqueFor = timeout + 5*time.Minute
	}
	return opts
}

func (j RunTenantSchedule) UniqueID() string {
	return tenancy.UniqueKey(j.Tenant, j.TaskName)
}

func (j RunTenantSchedule) Handle(ctx context.Context) error {
	def, ok := module.TenantScheduleByName(j.TaskName)
	if !ok {
		return fmt.Errorf("jobs: unknown tenant schedule %q", j.TaskName)
	}
	if def.Run == nil {
		return fmt.Errorf("jobs: tenant schedule %q has no Run", j.TaskName)
	}

	run := func(ctx context.Context) error {
		return def.Run(ctx)
	}
	if !def.ShouldSkipIfBusy() {
		return run(ctx)
	}

	lock := tenancy.Cache(ctx).Lock("tenant-schedule:"+j.TaskName, def.ResolvedLockTTL())
	ran, err := lock.Run(ctx, run)
	if err != nil {
		return err
	}
	if !ran {
		slog.InfoContext(ctx, "Tenant schedule skipped; still running.",
			"task", j.TaskName)
	}
	return nil
}

func runOptions(def module.TenantSchedule) queue.Options {
	return queue.Options{
		Queue:   def.ResolvedQueue(),
		Timeout: def.ResolvedTimeout(),
		Tries:   1,
	}
}

// EnqueueTenantSchedule pushes one DispatchTenantScheduleShard per configured
// shard so workers fan the task out to ready tenants.
func EnqueueTenantSchedule(ctx context.Context, taskName string) error {
	if _, ok := module.TenantScheduleByName(taskName); !ok {
		return fmt.Errorf("jobs: unknown tenant schedule %q", taskName)
	}
	shards := tenancy.ConfigFrom(ctx).ScheduleShards
	if shards <= 0 {
		shards = 8
	}
	var errs []error
	for shard := 0; shard < shards; shard++ {
		_, err := tenancy.Dispatch(ctx, DispatchTenantScheduleShard{
			TaskName: taskName,
			Shard:    shard,
			Shards:   shards,
		})
		if err != nil {
			errs = append(errs, err)
		}
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("jobs: enqueue %q: %w", taskName, err)
	}
	return nil
}
