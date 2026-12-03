package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createWebAuthnCredentialsTable(ctx context.Context) error {
	return schema.Create(ctx, "webauthn_credentials", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("name").Default("Passkey")
		table.Text("credential_id")   // base64url of credential ID
		table.Text("credential_json") // marshaled webauthn.Credential
		table.Timestamps()
		table.Unique("credential_id")
		table.Index("user_id")
	})
}
