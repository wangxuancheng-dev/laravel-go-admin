package jobs

import (
	"context"
	"errors"

	"go.laravel.com/model"

	"app/actions/tenants"
	"app/models"
)

const migrateChunk = 200

// QueueTenantMigrations queues a migrate operation for the given tenant IDs,
// or for every ready/suspended tenant when ids is empty. When behindOnly is
// set, only tenants whose schema is behind or whose latest migrate failed are
// queued. Tenants are loaded in chunks so a large fleet does not need to fit
// in memory at once.
func QueueTenantMigrations(ctx context.Context, operator *models.User, ids []int64, behindOnly bool) (queued, busy int, err error) {
	query := migratableQuery(ids, behindOnly)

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
// behindOnly limits the walk to tenants that need a migration.
func EachMigratableTenant(ctx context.Context, behindOnly bool, fn func(models.Tenant) error) error {
	query := migratableQuery(nil, behindOnly)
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

func migratableQuery(ids []int64, behindOnly bool) *model.Builder[models.Tenant] {
	query := model.Query[models.Tenant]().
		WhereIn("status", []string{models.TenantReady, models.TenantSuspended}).
		OrderBy("id")
	if len(ids) > 0 {
		query = query.WhereIn("id", ids)
	}
	if behindOnly {
		query = tenants.FilterNeedsMigration(query, tenants.SchemaVersion())
	}
	return query
}
