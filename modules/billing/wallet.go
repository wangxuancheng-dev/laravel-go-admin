package billing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/internal/features"
	"app/internal/i18n"
	"app/internal/tenancy"
	"app/models"
	"app/modules/payments"
	"app/modules/wallet"
)

const walletProvider = "wallet"

// walletOption is a plan the tenant can renew by debiting a matching balance.
type walletOption struct {
	Slug       string `json:"slug"`
	Name       string `json:"name"`
	Amount     int64  `json:"amount"`
	Currency   string `json:"currency"`
	PeriodUnit string `json:"period_unit"`
	Days       int    `json:"days"` // period count for PeriodUnit
	Scale      int64  `json:"scale"`
}

// walletBalance is one currency ledger on the billing page.
type walletBalance struct {
	Currency string `json:"currency"`
	Scale    int64  `json:"scale"`
	Balance  int64  `json:"balance"`
}

func walletAccounts(ctx context.Context) ([]wallet.Account, error) {
	return model.Query[wallet.Account]().OrderBy("currency").OrderBy("scale").Get(ctx)
}

func walletBalances(accounts []wallet.Account) []walletBalance {
	out := make([]walletBalance, 0, len(accounts))
	for _, a := range accounts {
		out = append(out, walletBalance{Currency: a.Currency, Scale: a.Scale, Balance: a.Balance})
	}
	return out
}

func walletChoices(ctx context.Context, accounts []wallet.Account) []walletOption {
	var out []walletOption
	for _, plan := range payPlans(ctx) {
		if account, ok := walletAccountFor(plan, accounts); ok {
			unit, count := planPeriod(plan)
			out = append(out, walletOption{
				Slug: plan.Slug, Name: plan.Name, Amount: plan.PayAmount,
				Currency: plan.PayCurrency, PeriodUnit: unit, Days: count, Scale: account.Scale,
			})
		}
	}
	return out
}

func walletAccountFor(plan models.Plan, accounts []wallet.Account) (wallet.Account, bool) {
	needMajor := plan.PayAmount
	if needMajor <= 0 {
		return wallet.Account{}, false
	}
	for _, a := range accounts {
		if !payments.SameCurrency(plan.PayCurrency, a.Currency) {
			continue
		}
		scale := a.Scale
		if scale < 1 {
			scale = 1
		}
		if a.Balance >= payments.ScaleAmount(needMajor, scale) {
			return a, true
		}
	}
	return wallet.Account{}, false
}

func walletOffer(ctx context.Context, slug string) (models.Plan, wallet.Account, bool) {
	accounts, err := walletAccounts(ctx)
	if err != nil {
		return models.Plan{}, wallet.Account{}, false
	}
	for _, plan := range payPlans(ctx) {
		if plan.Slug != slug {
			continue
		}
		if account, ok := walletAccountFor(plan, accounts); ok {
			return plan, account, true
		}
	}
	return models.Plan{}, wallet.Account{}, false
}

func walletCheckoutOK(ctx context.Context, field validation.Field) error {
	if !tenancy.Enabled(ctx) || tenancy.From(ctx).Tenant == nil {
		return field.Fail("Billing requires tenancy")
	}
	if subscribedToStripe(*tenancy.From(ctx).Tenant) {
		return field.Fail("This workspace already has a Stripe subscription. Manage it in the billing portal.")
	}
	if _, _, ok := walletOffer(ctx, field.String()); !ok {
		return field.Fail("Wallet balance can't cover this plan.")
	}
	return nil
}

func checkoutWithWallet(r *web.Request, form CheckoutForm) *web.Response {
	tenant := tenancy.From(r).Tenant
	plan, account, _ := walletOffer(r, form.Plan)
	scale := account.Scale
	if scale < 1 {
		scale = 1
	}
	minor := payments.ScaleAmount(plan.PayAmount, scale)
	idem := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if idem == "" {
		idem = uuid.NewString()
	}
	// The plan is part of the key, or the debit for a cheap plan would also
	// pay for a dearer one asked for with the same Idempotency-Key.
	key := fmt.Sprintf("billing-wallet:%s:%s:%s", tenant.Code, plan.Slug, idem)
	// Debit from a tenant ctx entered off Platform (withdrawal-approve pattern).
	platform := tenancy.Platform(r)
	tenantCtx, err := tenancy.Enter(platform, *tenant)
	if err != nil {
		return web.Fail(err)
	}

	posted, err := wallet.Debit(tenantCtx, wallet.Posting{
		Currency: account.Currency, Scale: scale, Amount: minor,
		Key: key, Ref: "billing", Note: "Plan " + plan.Slug,
	})
	if errors.Is(err, wallet.ErrInsufficientBalance) {
		return i18n.Invalid(r, "plan", "Wallet balance can't cover this plan.")
	}
	if err != nil {
		return web.Fail(err)
	}

	if err := settleWalletRenew(platform, *tenant, plan, scale, minor, key); err != nil {
		if posted {
			_, findErr := model.Query[payments.Payment]().
				Where("idempotency_key", "=", key).First(platform)
			if db.IsNotFound(findErr) {
				if revErr := wallet.Reverse(tenantCtx, key); revErr != nil {
					return web.Fail(errors.Join(err, revErr))
				}
			} else if findErr != nil {
				return web.Fail(errors.Join(err, findErr))
			}
		}
		return web.Fail(err)
	}

	i18n.Flash(r, "status", "Plan renewed with wallet balance.")
	return web.Redirect(tenancy.Path(r, "/billing"))
}

// settleWalletRenew records a paid wallet billing payment on the platform DB
// and applies Renew. Retries with the same idempotency key re-enter Renew
// without debiting again when the debit key already exists. platform must
// already be tenancy.Platform (not a tenant request ctx after Debit).
func settleWalletRenew(platform context.Context, tenant models.Tenant, plan models.Plan, scale, minor int64, key string) error {
	existing, err := model.Query[payments.Payment]().Where("idempotency_key", "=", key).First(platform)
	if err == nil {
		if existing.BillingAppliedAt != nil {
			return nil
		}
		return applyWalletRenewal(platform, existing)
	}
	if !db.IsNotFound(err) {
		return fmt.Errorf("billing: lookup wallet payment: %w", err)
	}

	metaMap := periodMeta(plan)
	metaMap[billingModeKey] = billingModeProduct
	metaMap["plan"] = plan.Slug
	metaMap["tenant_code"] = tenant.Code
	metaMap["tenant_id"] = strconv.FormatInt(tenant.ID, 10)
	metaMap["pay"] = walletProvider
	meta, err := json.Marshal(metaMap)
	if err != nil {
		return err
	}
	now := date.Now(platform)
	payment := payments.Payment{
		Provider: walletProvider, Status: payments.StatusPaid,
		Source: billingSource, SourceID: tenant.Code,
		Amount: minor, AmountScale: scale,
		Currency: strings.ToLower(strings.TrimSpace(plan.PayCurrency)),
		Metadata: string(meta), IdempotencyKey: key, PaidAt: &now,
		HooksDue: true, // the money is debited: a renewal cut short is retried
	}
	if err := model.Create(platform, &payment); err != nil {
		return fmt.Errorf("billing: create wallet payment: %w", err)
	}
	return applyWalletRenewal(platform, payment)
}

// applyWalletRenewal claims the payment and extends the plan without opening a
// nested db.Transaction. The tenant debit already nested a savepoint on the
// request's platform transaction; another Transaction would hit ErrSavepointOpen.
func applyWalletRenewal(ctx context.Context, payment payments.Payment) error {
	meta := payment.Meta()
	features.EnsureLoaded(ctx)
	tenant, err := renewalTenant(ctx, meta)
	if err != nil {
		if db.IsNotFound(err) {
			return nil
		}
		return err
	}
	if !payment.CreatedAt.IsZero() && tenant.CreatedAt.After(payment.CreatedAt) {
		return nil
	}
	plan := features.NormalizePlan(ctx, meta["plan"])
	if plan == models.FreePlan {
		return nil
	}

	now := date.Now(ctx)
	claimed, err := db.Table("payments").
		WhereEq("id", payment.ID).
		WhereNull("billing_applied_at").
		Update(ctx, db.Values{"billing_applied_at": now, "updated_at": now})
	if err != nil {
		return err
	}
	if claimed == 0 {
		return nil
	}

	current, err := model.Find[models.Tenant](ctx, tenant.ID)
	if err != nil {
		return err
	}
	start := now
	if current.Plan == plan {
		for _, deadline := range []*time.Time{current.TrialEndsAt, current.PlanExpiresAt} {
			if deadline != nil && deadline.After(start) {
				start = *deadline
			}
		}
	}
	expires := extendFromMeta(start, meta)
	if err := model.Update(ctx, &current, db.Values{
		"plan": plan, "trial_ends_at": nil, "plan_expires_at": expires,
	}); err != nil {
		return err
	}
	current.Plan = plan
	current.TrialEndsAt = nil
	current.PlanExpiresAt = &expires
	return tenancy.Forget(ctx, current)
}
