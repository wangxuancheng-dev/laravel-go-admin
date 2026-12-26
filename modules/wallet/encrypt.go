package wallet

import (
	"context"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func encryptPayoutAccounts(ctx context.Context) error {
	return encryptColumns(ctx, "wallet_payout_accounts", "account_no")
}

func encryptWithdrawalAccounts(ctx context.Context) error {
	return encryptColumns(ctx, "wallet_withdrawal_requests", "account_no", "reference")
}

// encryptColumns turns plain string columns into text ones and encrypts the
// values already there. MySQL commits at the column change, so a run cut short
// may have encrypted some rows: the next one skips those.
func encryptColumns(ctx context.Context, table string, columns ...string) error {
	if err := schema.Alter(ctx, table, func(t *schema.Blueprint) {
		for _, column := range columns {
			t.Text(column).Change()
		}
	}); err != nil {
		return err
	}
	for _, column := range columns {
		rows, err := db.Table(table).Select("id", column+" as plain").Get[struct {
			ID    int64
			Plain string
		}](ctx)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if _, err := crypt.DecryptString(ctx, row.Plain); err == nil {
				continue
			}
			if _, err := db.Table(table).WhereEq("id", row.ID).
				Update(ctx, db.Values{column: crypt.NewEncrypted(row.Plain)}); err != nil {
				return err
			}
		}
	}
	return nil
}
