package migrations

import (
	"context"

	"app/internal/schemautil"
)

// usersEmailUniqueIncludingTrashed makes users.email unique across trash too,
// so creating the same email again points admins at restore instead of a
// second account. Replaces a prior partial/functional index when present.
func usersEmailUniqueIncludingTrashed(ctx context.Context) error {
	return schemautil.ReplaceUnique(ctx, "users_email_unique", "users", "email")
}
