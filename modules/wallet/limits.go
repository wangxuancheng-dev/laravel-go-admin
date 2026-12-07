package wallet

import (
	"context"
	"fmt"
	"math"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/schema"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/tenancy"
)

type AmountLimit struct {
	ID            int64  `json:"id"`
	Currency      string `json:"currency"`
	Scale         int64  `json:"scale"`
	DepositMin    int64  `json:"deposit_min"`
	DepositMax    int64  `json:"deposit_max"`
	WithdrawalMin int64  `json:"withdrawal_min"`
	WithdrawalMax int64  `json:"withdrawal_max"`
}

func (AmountLimit) TableName() string { return "wallet_amount_limits" }

func createAmountLimits(ctx context.Context) error {
	return schema.Create(ctx, "wallet_amount_limits", func(t *schema.Blueprint) {
		t.ID()
		t.String("currency")
		t.BigInteger("scale").Default(1)
		t.BigInteger("deposit_min").Default(0)
		t.BigInteger("deposit_max").Default(0)
		t.BigInteger("withdrawal_min").Default(0)
		t.BigInteger("withdrawal_max").Default(0)
		t.Unique("currency", "scale")
	})
}

func inputError(field, message string) error {
	return &web.InputError{Fields: validation.Errors{{Field: field, Messages: []string{message}}}}
}

// AssertRequestAmount compares whole currency units, before conversion to ledger units.
func AssertRequestAmount(ctx context.Context, kind, currency string, scale, amount int64) error {
	if scale < 1 || amount <= 0 || amount > math.MaxInt64/scale {
		return inputError("amount", "Enter a positive amount that fits the wallet balance.")
	}
	limit, err := model.Query[AmountLimit]().Where("currency", "=", strings.ToUpper(strings.TrimSpace(currency))).Where("scale", "=", scale).First(ctx)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var min, max int64
	switch kind {
	case "deposit":
		min, max = limit.DepositMin, limit.DepositMax
	case "withdrawal":
		min, max = limit.WithdrawalMin, limit.WithdrawalMax
	default:
		return fmt.Errorf("wallet: unknown request kind %q", kind)
	}
	if amount < min || max > 0 && amount > max {
		return inputError("amount", "Amount is outside the workspace limits.")
	}
	return nil
}

type limitForm struct {
	Currency      string `json:"currency"`
	Scale         int64  `json:"scale"`
	DepositMin    int64  `json:"deposit_min"`
	DepositMax    int64  `json:"deposit_max"`
	WithdrawalMin int64  `json:"withdrawal_min"`
	WithdrawalMax int64  `json:"withdrawal_max"`
}

func (f *limitForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Currency, rule.Required, rule.Max(16)),
		rule.Field(&f.Scale, rule.Required, rule.Min(1)),
		rule.Field(&f.DepositMin, rule.Min(0)),
		rule.Field(&f.DepositMax, rule.Min(0)),
		rule.Field(&f.WithdrawalMin, rule.Min(0)),
		rule.Field(&f.WithdrawalMax, rule.Min(0)),
	)
}

func LimitStore(r *web.Request) *web.Response {
	if tenancy.From(r).Tenant == nil {
		return web.Abort(404)
	}
	f, err := r.Validate[limitForm]()
	if err != nil {
		return web.Fail(err)
	}
	if f.DepositMax > 0 && f.DepositMax < f.DepositMin {
		return web.Fail(inputError("deposit_max", "Maximum cannot be less than minimum."))
	}
	if f.WithdrawalMax > 0 && f.WithdrawalMax < f.WithdrawalMin {
		return web.Fail(inputError("withdrawal_max", "Maximum cannot be less than minimum."))
	}
	_, err = model.Upsert(r, []AmountLimit{{
		Currency: strings.ToUpper(strings.TrimSpace(f.Currency)), Scale: f.Scale,
		DepositMin: f.DepositMin, DepositMax: f.DepositMax, WithdrawalMin: f.WithdrawalMin, WithdrawalMax: f.WithdrawalMax,
	}}, []string{"currency", "scale"}, "deposit_min", "deposit_max", "withdrawal_min", "withdrawal_max")
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect(tenancy.Path(r, "/wallet"))
}
