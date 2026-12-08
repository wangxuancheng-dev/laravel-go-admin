package tenancy

import (
	"context"
	"path"
	"strconv"

	"go.laravel.com/cache"
	"go.laravel.com/config"

	"app/internal/module"
)

// The cache, rate limiter and file disks are shared by every tenant, so keys
// and paths written from tenant code go through these helpers. With tenancy
// off they return their input unchanged.

// Key prefixes a cache or rate-limit key with the bound tenant or console.
func Key(ctx context.Context, key string) string {
	return keyPrefix(ctx) + key
}

func keyPrefix(ctx context.Context) string {
	state := From(ctx)
	switch {
	case state.Tenant != nil:
		return "tenant:" + strconv.FormatInt(state.Tenant.ID, 10) + ":"
	case state.Scope == module.Platform:
		return "platform:"
	}
	return ""
}

// Cache returns the default cache store with keys scoped like Key. Flush on it
// still empties the whole store.
func Cache(ctx context.Context) *cache.Cache {
	cfg := config.From(ctx).Cache
	return cache.New(cache.Use(cfg.Store).Resolve(ctx).Store(), cfg.Prefix+keyPrefix(ctx))
}

// SharedCache returns the default cache store with a platform-wide prefix for
// data every tenant and the platform console share (plan matrices, limits).
func SharedCache(ctx context.Context) *cache.Cache {
	cfg := config.From(ctx).Cache
	return cache.New(cache.Use(cfg.Store).Resolve(ctx).Store(), cfg.Prefix+"shared:")
}

// FilePath scopes a path on a storage disk to the bound tenant, as
// tenants/{id}/{name}, or platform/{name} in the platform console.
func FilePath(ctx context.Context, name string) string {
	state := From(ctx)
	switch {
	case state.Tenant != nil:
		return path.Join("tenants", strconv.FormatInt(state.Tenant.ID, 10), name)
	case state.Scope == module.Platform:
		return path.Join("platform", name)
	}
	return name
}
