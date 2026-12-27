package wallet

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/schema"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/tenancy"
	"app/modules/payments"
	"app/modules/privacy"
)

type PayoutAccount struct {
	ID              int64                   `json:"id"`
	Label           string                  `json:"label"`
	BankCode        string                  `json:"bank_code"`
	BankName        string                  `json:"bank_name"`
	AccountName     string                  `json:"account_name"`
	AccountNo       crypt.Encrypted[string] `json:"-"`
	Currency        string                  `json:"currency"`
	AccountType     string                  `json:"account_type"`
	IsDefault       bool                    `json:"is_default"`
	DefaultCurrency *string                 `json:"-"`
	CreatedAt       time.Time               `json:"created_at"`
	UpdatedAt       time.Time               `json:"updated_at"`
}

func (PayoutAccount) TableName() string { return "wallet_payout_accounts" }

func (a PayoutAccount) MarshalJSON() ([]byte, error) {
	type account PayoutAccount
	return json.Marshal(struct {
		account
		AccountNo string `json:"account_no"`
	}{account(a), a.AccountNo.Value})
}

func createPayoutAccounts(ctx context.Context) error {
	return schema.Create(ctx, "wallet_payout_accounts", func(t *schema.Blueprint) {
		t.ID()
		t.String("label")
		t.String("bank_code")
		t.String("bank_name")
		t.String("account_name")
		t.Text("account_no") // encrypted
		t.String("currency")
		t.String("account_type")
		t.Boolean("is_default").Default(false)
		t.String("default_currency").Nullable()
		t.Unique("default_currency")
		t.Timestamps()
	})
}

func init() {
	privacy.Register(privacy.Source{
		Type:  "payout_account",
		Allow: func(ctx context.Context) bool { return authz.Can(ctx, "wallet.manage") },
		Fields: func(ctx context.Context, id int64) (map[string]string, error) {
			account, err := model.Find[PayoutAccount](ctx, id)
			return map[string]string{"account_no": account.AccountNo.Value}, err
		},
	})
	privacy.Register(privacy.Source{
		Type:  "withdrawal",
		Allow: func(ctx context.Context) bool { return authz.Can(ctx, "wallet.view") },
		Fields: func(ctx context.Context, id int64) (map[string]string, error) {
			tenant := tenancy.From(ctx).Tenant
			if tenant == nil {
				return nil, nil
			}
			row, err := model.Query[WithdrawalRequest]().Where("tenant_id", "=", tenant.ID).Find(tenancy.Platform(ctx), id)
			return map[string]string{"account_no": row.AccountNo.Value, "reference": row.Reference.Value}, err
		},
	})
}

type payoutAccountForm struct {
	Label       string `json:"label"`
	BankCode    string `json:"bank_code"`
	BankName    string `json:"bank_name"`
	AccountName string `json:"account_name"`
	AccountNo   string `json:"account_no"`
	Currency    string `json:"currency"`
	AccountType string `json:"account_type"`
	IsDefault   bool   `json:"is_default"`
}

func (f *payoutAccountForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Label, rule.Required, rule.Max(100)),
		rule.Field(&f.Currency, rule.Required, rule.Max(16)),
		rule.Field(&f.BankCode, rule.Required, rule.Max(32)),
		rule.Field(&f.BankName, rule.Max(100)),
		rule.Field(&f.AccountName, rule.Required, rule.Max(80)),
		rule.Field(&f.AccountNo, rule.Required, rule.Max(64)),
		rule.Field(&f.AccountType, rule.Max(50)),
	)
}

func PayoutAccountStore(r *web.Request) *web.Response {
	return savePayoutAccount(r, &PayoutAccount{})
}

func PayoutAccountUpdate(r *web.Request) *web.Response {
	if tenancy.From(r).Tenant == nil {
		return web.Abort(404)
	}
	account, err := model.FromRoute[PayoutAccount](r, "account")
	if err != nil {
		return web.Fail(err)
	}
	return savePayoutAccount(r, &account)
}

func savePayoutAccount(r *web.Request, account *PayoutAccount) *web.Response {
	if tenancy.From(r).Tenant == nil {
		return web.Abort(404)
	}
	f, err := r.Validate[payoutAccountForm]()
	if err != nil {
		return web.Fail(err)
	}
	currency := strings.ToUpper(strings.TrimSpace(f.Currency))
	if IsCryptoCurrency(currency) {
		return web.Fail(inputError("currency", "Choose a bank account currency."))
	}
	code := strings.ToUpper(strings.TrimSpace(f.BankCode))
	name := strings.TrimSpace(f.BankName)
	if bank, ok := payments.BankByCode(code); ok {
		if bank.Currency != currency {
			return web.Fail(inputError("bank_code", "Choose a bank for this currency."))
		}
		name = bank.Name
	} else if name == "" {
		return web.Fail(inputError("bank_name", "Enter the bank name."))
	}
	account.Label, account.Currency = strings.TrimSpace(f.Label), currency
	account.BankName, account.BankCode = name, code
	number := privacy.Keep(strings.TrimSpace(f.AccountNo), account.AccountNo.Value, privacy.Account)
	account.AccountName, account.AccountNo = strings.TrimSpace(f.AccountName), crypt.NewEncrypted(number)
	account.AccountType, account.IsDefault = strings.TrimSpace(f.AccountType), f.IsDefault
	account.DefaultCurrency = nil
	err = db.Transaction(r, func(tx context.Context) error {
		if f.IsDefault {
			account.DefaultCurrency = &currency
			if _, err := db.Table("wallet_payout_accounts").WhereEq("default_currency", currency).
				Update(tx, db.Values{"is_default": false, "default_currency": nil}); err != nil {
				return err
			}
		}
		if account.ID == 0 {
			return model.Create(tx, account)
		}
		return model.Save(tx, account)
	})
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect(tenancy.Path(r, "/wallet"))
}

func PayoutAccountDestroy(r *web.Request) *web.Response {
	if tenancy.From(r).Tenant == nil {
		return web.Abort(404)
	}
	account, err := model.FromRoute[PayoutAccount](r, "account")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &account); err != nil {
		return web.Fail(err)
	}
	return web.Redirect(tenancy.Path(r, "/wallet"))
}
