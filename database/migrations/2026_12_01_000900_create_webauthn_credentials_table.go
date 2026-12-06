package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createWebAuthnCredentialsTable keys credentials by a hash of their ID: an
// ID may be up to 1023 bytes, longer than MySQL can index.
func createWebAuthnCredentialsTable(ctx context.Context) error {
	return schema.Create(ctx, "webauthn_credentials", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("name").Default("Passkey")
		table.Text("credential_id")              // base64url of credential ID
		table.Char("credential_hash").Length(64) // sha256 hex of credential_id
		table.Text("credential_json")            // marshaled webauthn.Credential
		table.Timestamps()
		table.Unique("credential_hash")
		table.Index("user_id")
	})
}
