package tenancy

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/config"
)

// Matches go.laravel.com's queue:restart signal (queue_commands.go).
const (
	queueRestartKey = "laravel:queue-restart"
	queueSignalTTL  = 10 * 365 * 24 * time.Hour
)

// builtInCacheStores are the only named stores platform ops may flush besides
// the configured default. Arbitrary names are refused so a typo can't panic.
var builtInCacheStores = map[string]bool{
	"memory": true, "database": true, "redis": true, "failover": true, "discard": true,
}

// FlushCache clears a cache store the way `cache:clear` does. An empty store
// name clears CACHE_STORE. Returns the store that was cleared.
func FlushCache(ctx context.Context, store string) (string, error) {
	cfg := config.From(ctx).Cache
	name := strings.TrimSpace(store)
	if name == "" || name == cfg.Store {
		if err := cache.Flush(ctx); err != nil {
			return cfg.Store, err
		}
		return cfg.Store, nil
	}
	if !builtInCacheStores[name] {
		return "", fmt.Errorf("cache store %q isn't allowed", name)
	}
	if err := cache.Use(name).Flush(ctx); err != nil {
		return name, err
	}
	return name, nil
}

// SignalQueueRestart asks every queue:work process to exit after its current
// job, the same as `queue:restart`. Workers must share CACHE_STORE.
func SignalQueueRestart(ctx context.Context) error {
	// Same key and store as the framework's queue:restart (not tenancy.Cache).
	return cache.Put(ctx, queueRestartKey, time.Now().Format(time.RFC3339Nano), queueSignalTTL)
}
