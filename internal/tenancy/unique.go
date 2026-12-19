package tenancy

import (
	"context"
	"reflect"
	"strings"

	"go.laravel.com/queue"

	"app/internal/module"
)

// Dispatch stamps the bound tenant code onto jobs that carry one, then queues
// the job. Unique locks are not tenant-scoped by the framework, so UniqueID
// must include that code.
func Dispatch(ctx context.Context, job any) (queue.JobID, error) {
	return queue.Dispatch(ctx, withTenant(ctx, job))
}

// UniqueKey joins a tenant or console code with a job's own identity.
func UniqueKey(tenant string, parts ...string) string {
	if tenant == "" {
		tenant = "default"
	}
	if len(parts) == 0 {
		return tenant
	}
	return tenant + ":" + strings.Join(parts, ":")
}

func tenantCode(ctx context.Context) string {
	state := From(ctx)
	switch {
	case state.Tenant != nil && state.Tenant.Code != "":
		return state.Tenant.Code
	case state.Scope == module.Platform:
		return "platform"
	}
	return "default"
}

func withTenant(ctx context.Context, job any) any {
	code := tenantCode(ctx)
	v := reflect.ValueOf(job)
	if !v.IsValid() {
		return job
	}
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			return job
		}
		stampTenant(v.Elem(), code)
		return job
	case reflect.Struct:
		cp := reflect.New(v.Type()).Elem()
		cp.Set(v)
		stampTenant(cp, code)
		return cp.Interface()
	default:
		return job
	}
}

func stampTenant(v reflect.Value, code string) {
	if v.Kind() != reflect.Struct {
		return
	}
	if f := v.FieldByName("Tenant"); f.IsValid() && f.CanSet() && f.Kind() == reflect.String && f.String() == "" {
		f.SetString(code)
	}
	for i := 0; i < v.NumField(); i++ {
		if v.Type().Field(i).Anonymous {
			stampTenant(v.Field(i), code)
		}
	}
}
