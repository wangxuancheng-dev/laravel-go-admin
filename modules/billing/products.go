package billing

import (
	"context"
	"fmt"
	"strconv"

	"github.com/google/uuid"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/internal/features"
	"app/internal/tenancy"
	"app/models"
	"app/modules/payments"
)

// Renewals through payment products: the platform prices a plan (amount,
// currency, days) and marks products billing-scoped; a tenant pays once and
// the Paid event extends the plan. Stripe keeps its own subscription path.

const (
	billingSource      = "billing"
	billingModeKey     = "billing_mode"
	billingModeProduct = "product"
	defaultPayDays     = 30
)

// payOption is a plan a tenant can buy with a payment product.
type payOption struct {
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
	Days     int    `json:"days"`
}

// payMethod is a billing-scoped platform payment product.
type payMethod struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Provider string `json:"provider"`
	Currency string `json:"currency"`
}

func payPlans(ctx context.Context) []models.Plan {
	var out []models.Plan
	for _, plan := range features.Catalog(ctx) {
		if plan.SelfServe && plan.PayAmount > 0 && plan.PayCurrency != "" {
			out = append(out, plan)
		}
	}
	return out
}

func payChoices(ctx context.Context) ([]payOption, []payMethod, error) {
	products, err := payments.BillingProducts(tenancy.Platform(ctx))
	if err != nil {
		return nil, nil, err
	}
	var methods []payMethod
	for _, p := range products {
		methods = append(methods, payMethod{ID: p.ID, Name: p.Name, Provider: p.Provider, Currency: p.Currency})
	}
	var options []payOption
	for _, plan := range payPlans(ctx) {
		for _, m := range methods {
			if payments.SameCurrency(plan.PayCurrency, m.Currency) {
				options = append(options, payOption{
					Slug: plan.Slug, Name: plan.Name, Amount: plan.PayAmount,
					Currency: plan.PayCurrency, Days: planDays(plan),
				})
				break
			}
		}
	}
	return options, methods, nil
}

func planDays(plan models.Plan) int {
	if plan.PayDays > 0 {
		return plan.PayDays
	}
	return defaultPayDays
}

// payProduct loads a platform product tenants may pay billing with.
func payProduct(ctx context.Context, id int64) (payments.Product, bool) {
	product, err := model.Find[payments.Product](tenancy.Platform(ctx), id)
	if err != nil || !payments.BillingUsable(product) {
		return payments.Product{}, false
	}
	return product, true
}

// payOffer pairs a plan on sale for payment products with a usable product in
// the plan's currency.
func payOffer(ctx context.Context, slug string, productID int64) (models.Plan, payments.Product, bool) {
	product, ok := payProduct(ctx, productID)
	if !ok {
		return models.Plan{}, payments.Product{}, false
	}
	for _, plan := range payPlans(ctx) {
		if plan.Slug == slug && payments.SameCurrency(plan.PayCurrency, product.Currency) {
			return plan, product, true
		}
	}
	return models.Plan{}, payments.Product{}, false
}

func checkoutWithProduct(r *web.Request, form CheckoutForm) *web.Response {
	tenant := tenancy.From(r).Tenant
	plan, product, _ := payOffer(r, form.Plan, form.ProductID)

	billing := billingURL(r)
	notify := tenancy.AbsoluteURL(r, tenancy.ConfigFrom(r).PlatformHost, "/payments/"+product.Provider+"/notify")
	_, result, err := payments.CollectBillingProduct(tenancy.Platform(r), product.ID, payments.CreateInput{
		Source:         billingSource,
		SourceID:       tenant.Code,
		Amount:         plan.PayAmount,
		IdempotencyKey: fmt.Sprintf("billing:%s:%s:%s", tenant.Code, plan.Slug, uuid.NewString()),
		Metadata: map[string]string{
			billingModeKey: billingModeProduct,
			"plan":         plan.Slug,
			"tenant_code":  tenant.Code,
			"tenant_id":    strconv.FormatInt(tenant.ID, 10),
			"period_days":  strconv.Itoa(planDays(plan)),
		},
		SuccessURL: billing + "?status=success",
		CancelURL:  billing,
		Params: map[string]string{
			// Billing payments live on the platform database, so the channel
			// must call back there, not on the tenant's host.
			"callback_url": notify,
			"return_url":   billing + "?status=success",
			"client_ref":   tenant.Code,
			"user_id":      tenant.Code,
		},
	})
	if err != nil {
		return web.Fail(err)
	}
	if result.URL == "" {
		return web.Fail(fmt.Errorf("billing: %s returned no checkout link", product.Provider))
	}
	return inertia.Location(result.URL)
}

// Renew extends a tenant's plan once its product payment is paid: from the
// current expiry while the same plan is still running, else from now. The
// payments core publishes Paid once per payment, so a repeated notify can't
// extend it twice. Stripe payments are applied by Stripe's own webhook.
func Renew(ctx context.Context, e payments.Paid) error {
	meta := e.Payment.Meta()
	if e.Payment.Source != billingSource || meta[billingModeKey] != billingModeProduct {
		return nil
	}
	platform := tenancy.Platform(ctx)
	features.EnsureLoaded(platform)
	tenant, err := model.Query[models.Tenant]().Where("code", "=", meta["tenant_code"]).First(platform)
	if err != nil {
		if db.IsNotFound(err) {
			return nil
		}
		return err
	}
	plan := features.NormalizePlan(meta["plan"])
	if plan == models.FreePlan {
		return nil
	}
	days, _ := strconv.Atoi(meta["period_days"])
	if days <= 0 {
		days = defaultPayDays
	}
	now := date.Now(ctx)
	start := now
	if tenant.Plan == plan && tenant.PlanExpiresAt != nil && tenant.PlanExpiresAt.After(now) {
		start = *tenant.PlanExpiresAt
	}
	expires := start.AddDate(0, 0, days)
	return features.SetPlan(platform, &tenant, plan, nil, &expires)
}
