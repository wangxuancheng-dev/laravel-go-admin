package migrations

import (
	"context"

	"go.laravel.com/db"
)

// resetPlanEntitlements drops a matrix saved before modules declared their
// features: it names features that are gone and lacks the new ones, so every
// plan falls back to what the modules declare.
func resetPlanEntitlements(ctx context.Context) error {
	_, err := db.Table("plan_entitlements").Delete(ctx)
	return err
}
