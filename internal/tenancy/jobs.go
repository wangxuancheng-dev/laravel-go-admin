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

	"app/internal/module"
	"app/models"
)

// ErrNoTenant fails a tenant job that was dispatched outside any tenant.
var ErrNoTenant = errors.New("tenancy: tenant job dispatched without a tenant")

// Job is embedded by every job that works on tenant data. Its middleware binds
// the attempt to the tenant whose request, job or EachTenant call dispatched it.
// A job that defines its own Middleware must list BindTenant first.
type Job struct{}

func (Job) Middleware() []queue.Middleware { return []queue.Middleware{BindTenant} }
func (Job) jobScope() module.Scope         { return module.Tenant }

// PlatformJob is embedded by jobs that work on the platform database.
type PlatformJob struct{}

func (PlatformJob) Middleware() []queue.Middleware { return []queue.Middleware{BindPlatform} }
func (PlatformJob) jobScope() module.Scope         { return module.Platform }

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
		return queue.Release(5 * time.Minute)
	}

	ctx, err = Enter(ctx, tenant)
	if err != nil {
		return err
	}
	return next(ctx)
}

func BindPlatform(ctx context.Context, next func(ctx context.Context) error) error {
	return next(enterPlatform(ctx))
}

// CheckJobs makes sure every queued job declares where it runs, so a tenant
// job can never fall through to the platform database.
func CheckJobs(jobs []any) error {
	bindTenant := reflect.ValueOf(BindTenant).Pointer()
	bindPlatform := reflect.ValueOf(BindPlatform).Pointer()

	var errs []error
	for _, job := range jobs {
		scoped, ok := job.(interface {
			jobScope() module.Scope
			Middleware() []queue.Middleware
		})
		if !ok {
			errs = append(errs, fmt.Errorf("tenancy: job %T must embed tenancy.Job or tenancy.PlatformJob", job))
			continue
		}

		want := bindTenant
		if scoped.jobScope() == module.Platform {
			want = bindPlatform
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
	if !Enabled(ctx) {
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
		tenantCtx, err := Enter(ctx, tenant)
		if err == nil {
			err = fn(tenantCtx)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("tenant %s: %w", tenant.Code, err))
		}
	}
	return errors.Join(errs...)
}
