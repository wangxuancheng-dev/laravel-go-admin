package billing

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/entitlements"
	"app/internal/features"
	"app/internal/tenancy"
	"app/models"
	"app/modules/payments"
)

const paymentProvider = "stripe"

func ShowPlan(r *web.Request) *web.Response {
	return entitlements.ShowMine(r)
}

// CheckoutForm starts a plan purchase. Without ProductID the plan is bought
// as a Stripe subscription; with one, a single payment through that platform
// payment product buys one PayPeriodUnit × PayDays of the plan. Wallet
// debits the tenant balance for the same priced period without a channel charge.
type CheckoutForm struct {
	Plan      string   `json:"plan" transform:"lowercase"`
	Addons    []string `json:"addons"`
	ProductID int64    `json:"product_id"`
	Wallet    bool     `json:"wallet"`
}

func (f *CheckoutForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Plan, rule.Required, rule.Func(f.checkoutOK)),
		rule.Field(&f.ProductID, rule.Min(0), rule.Func(f.productOK)),
		rule.Field(&f.Addons, rule.Max(20), rule.Each(rule.Max(50), rule.Func(f.addonOK))),
	)
}

func (f *CheckoutForm) addonOK(ctx context.Context, field validation.Field) error {
	if f.ProductID > 0 || f.Wallet {
		return field.Fail("Add-ons are only sold with a Stripe subscription.")
	}
	return addonOK(ctx, field)
}

func (f *CheckoutForm) productOK(ctx context.Context, field validation.Field) error {
	if f.ProductID == 0 {
		return nil
	}
	if f.Wallet {
		return field.Fail("Choose wallet or a payment product, not both.")
	}
	if _, ok := payProduct(ctx, f.ProductID); !ok {
		return field.Fail("This payment method can't be used for billing.")
	}
	return nil
}

func (f *CheckoutForm) checkoutOK(ctx context.Context, field validation.Field) error {
	if f.Wallet {
		return walletCheckoutOK(ctx, field)
	}
	if f.ProductID == 0 {
		return checkoutOK(ctx, field)
	}
	if !tenancy.Enabled(ctx) || tenancy.From(ctx).Tenant == nil {
		return field.Fail("Billing requires tenancy")
	}
	if subscribedToStripe(*tenancy.From(ctx).Tenant) {
		return field.Fail("This workspace already has a Stripe subscription. Manage it in the billing portal.")
	}
	if _, _, ok := payOffer(ctx, field.String(), f.ProductID); !ok {
		return field.Fail("This plan can't be bought with that payment method.")
	}
	return nil
}

func subscribedToStripe(tenant models.Tenant) bool {
	return tenant.StripePaid() || (tenant.StripeSubscriptionID != nil && *tenant.StripeSubscriptionID != "")
}

func addonOK(ctx context.Context, field validation.Field) error {
	offers, err := addonOffers(ctx)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(offers, func(a models.PlanAddon) bool { return a.Slug == field.String() }) {
		return field.Fail("This add-on can't be bought here.")
	}
	return nil
}

func checkoutOK(ctx context.Context, field validation.Field) error {
	if !tenancy.Enabled(ctx) || tenancy.From(ctx).Tenant == nil {
		return field.Fail("Billing requires tenancy")
	}
	if subscribedToStripe(*tenancy.From(ctx).Tenant) {
		return field.Fail("This workspace already has a Stripe subscription. Manage it in the billing portal.")
	}
	if !payments.Enabled(paymentProvider) {
		return field.Fail("Stripe billing is not configured")
	}
	if _, ok := offer(ctx, field.String()); !ok {
		return field.Fail("This plan can't be bought here.")
	}
	return nil
}

// offers are the plans a tenant can subscribe to at checkout.
func offers(ctx context.Context) []models.Plan {
	var out []models.Plan
	for _, plan := range features.Catalog(ctx) {
		if plan.SelfServe && plan.StripePrice != "" {
			out = append(out, plan)
		}
	}
	return out
}

func offer(ctx context.Context, slug string) (models.Plan, bool) {
	for _, plan := range offers(ctx) {
		if plan.Slug == slug {
			return plan, true
		}
	}
	return models.Plan{}, false
}

type planOption struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// addonOffers are the add-ons a tenant can add to a plan at checkout.
func addonOffers(ctx context.Context) ([]models.PlanAddon, error) {
	return model.Query[models.PlanAddon]().
		Where("enabled", "=", true).Where("stripe_price", "!=", "").
		OrderBy("sort").OrderBy("id").Get(tenancy.Platform(ctx))
}

type addonOption struct {
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type PortalForm struct {
	Note string `json:"note"`
}

func (f *PortalForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Note, rule.Func(portalOK)),
	)
}

func portalOK(ctx context.Context, field validation.Field) error {
	if !tenancy.Enabled(ctx) || tenancy.From(ctx).Tenant == nil {
		return field.Fail("Billing requires tenancy")
	}
	tenant := tenancy.From(ctx).Tenant
	if tenant.StripeCustomerID == nil || *tenant.StripeCustomerID == "" {
		return field.Fail("No Stripe customer for this workspace")
	}
	if !payments.Enabled(paymentProvider) {
		return field.Fail("Stripe billing is not configured")
	}
	return nil
}

func Show(r *web.Request) *web.Response {
	plan := models.FreePlan
	var stripeCustomer *string
	var trialEndsAt, planExpiresAt *time.Time
	tenantManaged := tenancy.Enabled(r) && tenancy.From(r).Tenant != nil
	if t := tenancy.From(r).Tenant; t != nil {
		plan = t.EffectivePlan(date.Now(r))
		stripeCustomer = t.StripeCustomerID
		trialEndsAt = t.TrialEndsAt
		planExpiresAt = t.PlanExpiresAt
	}
	current, _ := features.Find(r, plan)
	var options []planOption
	for _, p := range offers(r) {
		options = append(options, planOption{Slug: p.Slug, Name: p.Name})
	}
	var addons, active []addonOption
	subscribed := false
	if t := tenancy.From(r).Tenant; t != nil {
		subscribed = subscribedToStripe(*t)
		offered, err := addonOffers(r)
		if err != nil {
			return web.Fail(err)
		}
		addons = addonOptions(offered)
		carried, err := carriedAddons(r, *t)
		if err != nil {
			return web.Fail(err)
		}
		active = addonOptions(carried)
	}
	var payOptions []payOption
	var payMethods []payMethod
	var walletOptions []walletOption
	var balances []walletBalance
	if tenantManaged {
		accounts, err := walletAccounts(r)
		if err != nil {
			return web.Fail(err)
		}
		balances = walletBalances(accounts)
		if !subscribed {
			if payOptions, payMethods, err = payChoices(r); err != nil {
				return web.Fail(err)
			}
			walletOptions = walletChoices(r, accounts)
		}
	}
	return inertia.Render("admin/billing/Index", inertia.Props{
		"plan":            planOption{Slug: plan, Name: current.Name},
		"offers":          options,
		"addons":          addons,
		"active_addons":   active,
		"subscribed":      subscribed,
		"tenant_managed":  tenantManaged,
		"stripe_enabled":  payments.Enabled(paymentProvider),
		"stripe_customer": stripeCustomer,
		"pay_options":     payOptions,
		"pay_methods":     payMethods,
		"wallet_options":  walletOptions,
		"wallet_balances": balances,
		"trial_ends_at":   trialEndsAt,
		"plan_expires_at": planExpiresAt,
	})
}

func addonOptions(addons []models.PlanAddon) []addonOption {
	var out []addonOption
	for _, a := range addons {
		out = append(out, addonOption{Slug: a.Slug, Name: a.Name, Description: a.Description})
	}
	return out
}

// carriedAddons are the add-ons the tenant's subscription includes now, even
// ones the platform has since turned off.
func carriedAddons(ctx context.Context, tenant models.Tenant) ([]models.PlanAddon, error) {
	ids, err := actions.ActiveAddonIDs(ctx, tenant)
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	return model.Query[models.PlanAddon]().WhereIn("id", ids).
		OrderBy("sort").OrderBy("id").Get(tenancy.Platform(ctx))
}

func Checkout(r *web.Request) *web.Response {
	form, err := r.Validate[CheckoutForm]()
	if err != nil {
		return web.Fail(err)
	}
	if form.Wallet {
		return checkoutWithWallet(r, form)
	}
	if form.ProductID > 0 {
		return checkoutWithProduct(r, form)
	}
	tenant := tenancy.From(r).Tenant
	plan, _ := offer(r, form.Plan)
	chosen, err := chosenAddons(r, form.Addons)
	if err != nil {
		return web.Fail(err)
	}
	var addonSlugs, addonPrices []string
	for _, addon := range chosen {
		addonSlugs = append(addonSlugs, addon.Slug)
		addonPrices = append(addonPrices, addon.StripePrice)
	}
	metadata := map[string]string{
		"plan":        plan.Slug,
		"tenant_code": tenant.Code,
		"tenant_id":   strconv.FormatInt(tenant.ID, 10),
	}
	params := map[string]string{
		"plan":       plan.Slug,
		"price_id":   plan.StripePrice,
		"client_ref": tenant.Code,
	}
	if len(chosen) > 0 {
		metadata["addons"] = strings.Join(addonSlugs, ",")
		params["addon_slugs"] = metadata["addons"]
		params["addon_prices"] = strings.Join(addonPrices, ",")
	}
	customer := ""
	if tenant.StripeCustomerID != nil {
		customer = *tenant.StripeCustomerID
	}
	success := cmp.Or(envTrim("STRIPE_SUCCESS_URL"), billingURL(r)+"?status=success")
	cancel := cmp.Or(envTrim("STRIPE_CANCEL_URL"), billingURL(r))

	platform := tenancy.Platform(r)
	_, result, err := payments.Create(platform, payments.CreateInput{
		Provider:       paymentProvider,
		Source:         "billing",
		SourceID:       tenant.Code,
		IdempotencyKey: fmt.Sprintf("billing:%s:%s:%s", tenant.Code, plan.Slug, uuid.NewString()),
		Metadata:       metadata,
		SuccessURL:     success,
		CancelURL:      cancel,
		CustomerID:     customer,
		Params:         params,
	})
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Location(result.URL)
}

// chosenAddons returns the offered add-ons whose slugs were ticked, in catalog
// order and without repeats.
func chosenAddons(ctx context.Context, slugs []string) ([]models.PlanAddon, error) {
	if len(slugs) == 0 {
		return nil, nil
	}
	offered, err := addonOffers(ctx)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(offered, func(a models.PlanAddon) bool { return !slices.Contains(slugs, a.Slug) }), nil
}

func Portal(r *web.Request) *web.Response {
	if _, err := r.Validate[PortalForm](); err != nil {
		return web.Fail(err)
	}
	tenant := tenancy.From(r).Tenant
	returnURL := cmp.Or(envTrim("STRIPE_SUCCESS_URL"), billingURL(r))
	result, err := payments.Portal(r, paymentProvider, *tenant.StripeCustomerID, returnURL)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Location(result.URL)
}

// billingURL is where Stripe sends the browser back to: the billing page, not
// the POST-only endpoint that started the visit.
func billingURL(r *web.Request) string {
	return r.Root() + tenancy.Path(r, "/billing")
}

func envTrim(key string) string {
	return strings.TrimSpace(os.Getenv(key))
}
