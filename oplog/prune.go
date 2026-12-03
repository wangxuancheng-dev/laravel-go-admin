package oplog

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"app/models"
)

// Prune deletes operation logs older than keep from the database bound to ctx.
func Prune(ctx context.Context, keep time.Duration) (int64, error) {
	return model.Query[models.OperationLog]().
		Where("created_at", "<", date.Now(ctx).Add(-keep)).
		Delete(ctx)
}
