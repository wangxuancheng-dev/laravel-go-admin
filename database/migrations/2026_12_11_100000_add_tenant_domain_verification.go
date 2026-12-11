package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// addTenantDomainVerification adds DNS ownership verification state to custom
// domains. Existing rows default to "verified" so operator-configured domains
// keep serving traffic after upgrade.
func addTenantDomainVerification(ctx context.Context) error {
	return schema.Alter(ctx, "tenant_domains", func(table *schema.Blueprint) {
		table.String("status").Default("verified")
		table.String("verification_token").Default("")
		table.Timestamp("verified_at").Nullable()

		table.Index("status")
	})
}
