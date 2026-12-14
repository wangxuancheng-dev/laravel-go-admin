package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// addAPIClientAllowedIPs limits a client key to the addresses the integrator
// calls from (comma-separated IPs or CIDRs). Empty leaves the key usable anywhere.
func addAPIClientAllowedIPs(ctx context.Context) error {
	return schema.Alter(ctx, "api_clients", func(table *schema.Blueprint) {
		table.String("allowed_ips").Length(1000).Default("")
	})
}
