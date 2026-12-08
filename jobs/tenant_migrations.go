package jobs

import (
	"context"
	"errors"

	"go.laravel.com/model"

	"app/models"
)

const migrateChunk = 200

// QueueTenantMigrations queues a migrate operation for the given tenant IDs,
// or for every ready/suspended tenant when ids is empty. Tenants are loaded in
// chunks so a large fleet does not need to fit in memory at once.
func QueueTenantMigrations(ctx context.Context, operator *models.User, ids []int64) (queued, busy int, err error) {
	query := migratableQuery(ids)

	for batch, chunkErr := range query.ChunkByID(ctx, migrateChunk) {
		if chunkErr != nil {
			return queued, busy, chunkErr
		}
		for _, tenant := range batch {
			_, startErr := StartTenantOperation(ctx, tenant, models.OperationMigrate, "", operator)
			switch {
			case errors.Is(startErr, ErrTenantBusy):
				busy++
			case startErr != nil:
				return queued, busy, startErr
			default:
				queued++
			}
		}
	}
	return queued, busy, nil
}

// EachMigratableTenant walks ready/suspended tenants in chunks for sync CLI runs.
func EachMigratableTenant(ctx context.Context, fn func(models.Tenant) error) error {
	query := migratableQuery(nil)
	for batch, err := range query.ChunkByID(ctx, migrateChunk) {
		if err != nil {
			return err
		}
		for _, tenant := range batch {
			if err := fn(tenant); err != nil {
				return err
			}
		}
	}
	return nil
}

func migratableQuery(ids []int64) *model.Builder[models.Tenant] {
	query := model.Query[models.Tenant]().
		WhereIn("status", []string{models.TenantReady, models.TenantSuspended}).
		OrderBy("id")
	if len(ids) > 0 {
		query = query.WhereIn("id", ids)
	}
	return query
}
