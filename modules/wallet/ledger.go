package wallet

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/schema"
)

const (
	KindCredit = "credit"
	KindDebit  = "debit"
)

// ErrInsufficientBalance is returned when a debit exceeds the account.
var ErrInsufficientBalance = errors.New("wallet: insufficient balance")

// Account holds the workspace's balance in one currency. Amounts are in the
// channel's unit: Scale of them make one whole currency unit.
type Account struct {
	ID        int64     `json:"id"`
	Currency  string    `json:"currency"`
	Scale     int64     `json:"scale" db:",default"`
	Balance   int64     `json:"balance" db:",default"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Account) TableName() string { return "wallet_accounts" }

// Entry is one ledger line. Key makes a posting idempotent: a replayed event
// finds its entry already there and changes nothing.
type Entry struct {
	ID           int64     `json:"id"`
	AccountID    int64     `json:"account_id"`
	Kind         string    `json:"kind"`
	Amount       int64     `json:"amount"`
	BalanceAfter int64     `json:"balance_after" db:",default"`
	Ref          string    `json:"ref" db:",default"`
	Note         string    `json:"note" db:",default"`
	Key          string    `json:"key"`
	CreatedAt    time.Time `json:"created_at"`
}

func (Entry) TableName() string { return "wallet_entries" }

// Posting is one credit or debit to post.
type Posting struct {
	Currency string
	Scale    int64
	Amount   int64
	// Key is unique per posting, such as "payment:12:paid".
	Key  string
	Ref  string
	Note string
	// Overdraw lets a debit take the balance below zero, for money that has
	// already left: refusing it would only hide the debt.
	Overdraw bool
}

// Credit adds money to the wallet; it reports false when Key was posted before.
func Credit(ctx context.Context, p Posting) (bool, error) { return post(ctx, KindCredit, p) }

// Debit takes money out of the wallet; it reports false when Key was posted before.
func Debit(ctx context.Context, p Posting) (bool, error) { return post(ctx, KindDebit, p) }

// Reverse undoes a debit posting by key (restores balance and removes the
// entry) so a failed cross-database follow-up can retry the same key. Missing
// keys are a no-op; non-debit keys are refused.
func Reverse(ctx context.Context, key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		entry, err := model.Query[Entry]().Where("key", "=", key).First(ctx)
		if db.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if entry.Kind != KindDebit {
			return fmt.Errorf("wallet: reverse requires a debit key")
		}
		if _, err := db.Table("wallet_accounts").WhereEq("id", entry.AccountID).
			Increment(ctx, "balance", entry.Amount); err != nil {
			return err
		}
		_, err = db.Table("wallet_entries").WhereEq("id", entry.ID).Delete(ctx)
		return err
	})
}

func post(ctx context.Context, kind string, p Posting) (bool, error) {
	if p.Amount <= 0 {
		return false, nil
	}
	p.Currency = strings.ToUpper(strings.TrimSpace(p.Currency))
	if p.Scale < 1 {
		p.Scale = 1
	}
	posted := false
	err := db.Transaction(ctx, func(ctx context.Context) error {
		account, err := ensureAccount(ctx, p.Currency, p.Scale)
		if err != nil {
			return err
		}
		inserted, err := db.Table("wallet_entries").InsertOrIgnore(ctx, db.Values{
			"account_id": account.ID, "kind": kind, "amount": p.Amount, "balance_after": 0,
			"ref": p.Ref, "note": p.Note, "key": p.Key, "created_at": date.Now(ctx),
		})
		if err != nil || inserted == 0 {
			return err
		}
		accounts := db.Table("wallet_accounts").WhereEq("id", account.ID)
		if kind == KindCredit {
			_, err = accounts.Increment(ctx, "balance", p.Amount)
		} else {
			if !p.Overdraw {
				accounts = accounts.WhereGe("balance", p.Amount)
			}
			var updated int64
			updated, err = accounts.Decrement(ctx, "balance", p.Amount)
			if err == nil && updated != 1 {
				return ErrInsufficientBalance
			}
		}
		if err != nil {
			return err
		}
		balance, err := db.Table("wallet_accounts").WhereEq("id", account.ID).Value[int64](ctx, "balance")
		if err != nil {
			return err
		}
		if _, err := db.Table("wallet_entries").WhereEq("key", p.Key).Update(ctx, db.Values{"balance_after": balance}); err != nil {
			return err
		}
		posted = true
		return nil
	})
	return posted, err
}

func ensureAccount(ctx context.Context, currency string, scale int64) (Account, error) {
	now := date.Now(ctx)
	if _, err := db.Table("wallet_accounts").InsertOrIgnore(ctx, db.Values{
		"currency": currency, "scale": scale, "balance": 0, "created_at": now, "updated_at": now,
	}); err != nil {
		return Account{}, err
	}
	return model.Query[Account]().Where("currency", "=", currency).Where("scale", "=", scale).First(ctx)
}

func createWalletTables(ctx context.Context) error {
	if err := schema.Create(ctx, "wallet_accounts", func(table *schema.Blueprint) {
		table.ID()
		table.String("currency")
		table.BigInteger("scale").Default(1)
		table.BigInteger("balance").Default(0)
		table.Timestamps()

		table.Unique("currency", "scale")
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "wallet_entries", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("account_id").References("wallet_accounts").RestrictOnDelete()
		table.String("kind")
		table.BigInteger("amount")
		table.BigInteger("balance_after").Default(0)
		table.String("ref").Default("")
		table.String("note").Length(1000).Default("")
		table.String("key")
		table.Timestamp("created_at")

		table.Unique("key")
		table.Index("account_id")
	})
}
