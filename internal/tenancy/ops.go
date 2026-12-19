package tenancy

import (
	"context"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/config"
)

// Matches go.laravel.com's queue:restart signal (queue_commands.go).
const (
	queueRestartKey = "laravel:queue-restart"
	queueSignalTTL  = 10 * 365 * 24 * time.Hour
)

// FlushCache clears CACHE_STORE, the same as `cache:clear` with no store name.
func FlushCache(ctx context.Context) (string, error) {
	name := config.From(ctx).Cache.Store
	if err := cache.Flush(ctx); err != nil {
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
