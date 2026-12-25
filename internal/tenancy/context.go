package tenancy

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/log"

	"app/internal/module"
	"app/models"
)

type ctxKey struct{}

// tenantKey is the hidden log value that carries the tenant into queued jobs.
const tenantKey = "tenancy.tenant_id"

// State is the console and tenant a request or job is bound to.
type State struct {
	Scope  module.Scope
	Tenant *models.Tenant
	// Purpose is what the request's host serves; see Serves.
	Purpose string

	platform *db.DB
}

func withState(ctx context.Context, state State) context.Context {
	return context.WithValue(ctx, ctxKey{}, state)
}

// From returns the bound state; unbound code (commands, scheduled tasks) is in
// the tenant scope of the default database.
func From(ctx context.Context) State {
	state, _ := ctx.Value(ctxKey{}).(State)
	if state.Scope == "" {
		state.Scope = module.Tenant
	}
	return state
}

func ScopeOf(ctx context.Context) module.Scope {
	return From(ctx).Scope
}

// Path is a console path under the prefix of ctx's console, /admin or
// /platform. Sign-in and visitors' pages are outside both: don't use it there.
func Path(ctx context.Context, path string) string {
	return ScopeOf(ctx).Path(path)
}

// Enter binds ctx to the tenant's database. Jobs dispatched with the returned
// context run on the same tenant, and its log lines name the tenant.
func Enter(ctx context.Context, tenant models.Tenant) (context.Context, error) {
	conn, err := PoolFrom(ctx).OpenTenant(ctx, tenant)
	if err != nil {
		return nil, err
	}
	platform := From(ctx).platform
	if platform == nil {
		platform = db.From(ctx)
	}

	ctx = log.With(conn.Context(ctx), "tenant", tenant.Code)
	ctx = log.WithHidden(ctx, tenantKey, tenant.ID)
	ctx = withState(ctx, State{Scope: module.Tenant, Tenant: &tenant, platform: platform})
	// id/code only — never flip console=platform on platform handlers that Enter.
	stampTenantRef(ctx, tenant)
	return ctx, nil
}

// AsPlatform binds ctx to the platform console: its database, cache keys,
// queued jobs and links. Tenant code uses it to work on platform data.
func AsPlatform(ctx context.Context) context.Context {
	ctx = log.WithoutHidden(Platform(ctx), tenantKey)
	return withState(ctx, State{Scope: module.Platform})
}

// OnTenantDatabase reports whether ctx's queries reach a workspace's tables:
// always with tenancy off, and with it on only inside a tenant that hasn't
// been switched back to the platform database with Platform.
func OnTenantDatabase(ctx context.Context) bool {
	if !ConfigFrom(ctx).Enabled {
		return true
	}
	state := From(ctx)
	if state.Scope != module.Tenant || state.Tenant == nil {
		return false
	}
	platform := state.platform
	return platform == nil || (db.From(ctx) != platform && platform.Within(ctx) == platform)
}
