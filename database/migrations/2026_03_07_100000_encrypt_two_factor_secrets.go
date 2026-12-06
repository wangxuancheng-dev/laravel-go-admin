package migrations

import (
	"context"
	"encoding/json"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// encryptTwoFactorSecrets widens two_factor_secret to text and encrypts any
// plaintext secret / recovery-code rows left from before crypt.Encrypted.
func encryptTwoFactorSecrets(ctx context.Context) error {
	if err := schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.Text("two_factor_secret").Nullable().Change()
	}); err != nil {
		return err
	}

	type row struct {
		ID                     int64   `db:"id"`
		TwoFactorSecret        *string `db:"two_factor_secret"`
		TwoFactorRecoveryCodes *string `db:"two_factor_recovery_codes"`
	}
	rows, err := db.Table("users").
		Select("id", "two_factor_secret", "two_factor_recovery_codes").
		WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereNotNull("two_factor_secret").OrWhereRaw("two_factor_recovery_codes is not null")
		}).
		Get[row](ctx)
	if err != nil {
		return err
	}
	for _, row := range rows {
		values := db.Values{}

		if row.TwoFactorSecret != nil && *row.TwoFactorSecret != "" {
			if _, err := crypt.DecryptString(ctx, *row.TwoFactorSecret); err != nil {
				encrypted, err := crypt.EncryptString(ctx, *row.TwoFactorSecret)
				if err != nil {
					return err
				}
				values["two_factor_secret"] = encrypted
			}
		}

		if row.TwoFactorRecoveryCodes != nil && *row.TwoFactorRecoveryCodes != "" {
			if _, err := crypt.DecryptString(ctx, *row.TwoFactorRecoveryCodes); err != nil {
				var hashes []string
				if err := json.Unmarshal([]byte(*row.TwoFactorRecoveryCodes), &hashes); err != nil {
					return err
				}
				encrypted, err := crypt.Encrypt(ctx, hashes)
				if err != nil {
					return err
				}
				values["two_factor_recovery_codes"] = encrypted
			}
		}

		if len(values) == 0 {
			continue
		}
		if _, err := db.Table("users").Where("id", "=", row.ID).Update(ctx, values); err != nil {
			return err
		}
	}
	return nil
}
