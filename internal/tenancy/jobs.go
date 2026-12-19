package tenancy

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/log"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/tracing"

	"app/internal/module"
	"app/models"
)

// ErrNoTenant fails a tenant job that was dispatched outside any tenant.
var ErrNoTenant = errors.New("tenancy: tenant job dispatched without a tenant")

// Job is embedded by every job that works on tenant data. Its middleware binds
// the attempt to the tenant whose request, job or EachTenant call dispatched it.
// A job that defines its own Middleware must list BindTenant first.
// Tenant is the tenant code stamped at dispatch so UniqueID can scope locks.
type Job struct {
	Tenant string `json:"tenant,omitempty"`
}

func (Job) Middleware() []queue.Middleware { return []queue.Middleware{BindTenant} }
func (Job) jobScope() module.Scope         { return module.Tenant }

// PlatformJob is embedded by jobs that work on the platform database.
type PlatformJob struct{}

func (PlatformJob) Middleware() []queue.Middleware { return []queue.Middleware{BindPlatform} }
func (PlatformJob) jobScope() module.Scope         { return module.Platform }

// consoleJobScope marks jobs that follow the dispatching console's database
// (tenant when present, otherwise platform).
const consoleJobScope module.Scope = "console"

// ConsoleJob is for work that belongs to whichever console dispatched it,
// such as imports and exports available on both platform and tenant menus.
// Tenant is the tenant code, or "platform", stamped at dispatch for UniqueID.
type ConsoleJob struct {
	Tenant string `json:"tenant,omitempty"`
}

func (ConsoleJob) Middleware() []queue.Middleware { return []queue.Middleware{BindConsole} }
func (ConsoleJob) jobScope() module.Scope         { return consoleJobScope }

func BindTenant(ctx context.Context, next func(ctx context.Context) error) error {
	if !Enabled(ctx) {
		return next(withState(ctx, State{Scope: module.Tenant}))
	}

	id, ok := log.Hidden[int64](ctx, tenantKey)
	if !ok {
		return queue.Fail(ErrNoTenant)
	}

	tenant, err := model.Query[models.Tenant]().Find(Platform(ctx), id)
	if db.IsNotFound(err) {
		return queue.Delete()
	}
	if err != nil {
		return err
	}
	if !tenant.IsServing() {
		stampTenantHost(ctx, tenant)
		return queue.Release(5 * time.Minute)
	}

	ctx, err = Enter(ctx, tenant)
	if err != nil {
		return err
	}
	stampTenantHost(ctx, tenant)
	return next(ctx)
}

func BindPlatform(ctx context.Context, next func(ctx context.Context) error) error {
	ctx = enterPlatform(ctx)
	stampConsole(ctx, module.Platform)
	return next(ctx)
}

// BindConsole uses the tenant database when the job carries a tenant id,
// otherwise the platform database (platform-console dispatches).
func BindConsole(ctx context.Context, next func(ctx context.Context) error) error {
	if !Enabled(ctx) {
		return next(withState(ctx, State{Scope: module.Tenant}))
	}
	if _, ok := log.Hidden[int64](ctx, tenantKey); ok {
		return BindTenant(ctx, next)
	}
	return BindPlatform(ctx, next)
}

// CheckJobs makes sure every queued job declares where it runs, so a tenant
// job can never fall through to the platform database.
func CheckJobs(jobs []any) error {
	bindTenant := reflect.ValueOf(BindTenant).Pointer()
	bindPlatform := reflect.ValueOf(BindPlatform).Pointer()
	bindConsole := reflect.ValueOf(BindConsole).Pointer()

	var errs []error
	for _, job := range jobs {
		scoped, ok := job.(interface {
			jobScope() module.Scope
			Middleware() []queue.Middleware
		})
		if !ok {
			errs = append(errs, fmt.Errorf("tenancy: job %T must embed tenancy.Job, tenancy.PlatformJob, or tenancy.ConsoleJob", job))
			continue
		}

		want := bindTenant
		switch scoped.jobScope() {
		case module.Platform:
			want = bindPlatform
		case consoleJobScope:
			want = bindConsole
		}
		middleware := scoped.Middleware()
		if len(middleware) == 0 || reflect.ValueOf(middleware[0]).Pointer() != want {
			errs = append(errs, fmt.Errorf("tenancy: job %T overrides Middleware without listing its tenancy binder first", job))
		}
	}
	return errors.Join(errs...)
}

// EachTenant runs fn once per serving tenant with ctx bound to it, or once on
// the default database when tenancy is off. It keeps going past failures.
func EachTenant(ctx context.Context, fn func(ctx context.Context) error) error {
	return EachTenantShard(ctx, 0, 1, fn)
}

// EachTenantShard is EachTenant for one shard of ready tenants. shards <= 1
// visits every ready tenant. With shards > 1, only tenants whose id satisfies
// id % shards == shard run. When tenancy is off, only shard 0 runs fn once so
// a multi-shard enqueue still does the work exactly once.
func EachTenantShard(ctx context.Context, shard, shards int, fn func(ctx context.Context) error) error {
	if shards <= 1 {
		shard, shards = 0, 1
	} else if shard < 0 || shard >= shards {
		return fmt.Errorf("tenancy: shard %d out of range for %d shards", shard, shards)
	}

	if !Enabled(ctx) {
		if shard != 0 {
			return nil
		}
		return fn(withState(ctx, State{Scope: module.Tenant}))
	}

	tenants, err := model.Query[models.Tenant]().
		Where("status", "=", models.TenantReady).
		OrderBy("id").
		Get(Platform(ctx))
	if err != nil {
		return err
	}

	var errs []error
	for _, tenant := range tenants {
		if shards > 1 && int(tenant.ID%int64(shards)) != shard {
			continue
		}
		err := func() error {
			tenantCtx, span := tracing.Start(ctx, "tenant "+tenant.Code,
				"tenant.id", tenant.ID, "tenant.code", tenant.Code)
			defer span.End()
			tenantCtx, enterErr := Enter(tenantCtx, tenant)
			if enterErr != nil {
				return enterErr
			}
			return fn(tenantCtx)
		}()
		if err != nil {
			errs = append(errs, fmt.Errorf("tenant %s: %w", tenant.Code, err))
		}
	}
	return errors.Join(errs...)
}
