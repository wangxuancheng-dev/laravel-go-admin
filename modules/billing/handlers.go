package billing

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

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

type CheckoutForm struct {
	Plan string `json:"plan" transform:"lowercase"`
}

func (f *CheckoutForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Plan, rule.Required, rule.Func(checkoutOK)),
	)
}

func checkoutOK(ctx context.Context, field validation.Field) error {
	if !tenancy.Enabled(ctx) || tenancy.From(ctx).Tenant == nil {
		return field.Fail("Billing requires tenancy")
	}
	tenant := tenancy.From(ctx).Tenant
	if tenant.StripePaid() || (tenant.StripeSubscriptionID != nil && *tenant.StripeSubscriptionID != "") {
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
	tenantManaged := tenancy.Enabled(r) && tenancy.From(r).Tenant != nil
	if t := tenancy.From(r).Tenant; t != nil {
		plan = t.EffectivePlan(date.Now(r))
		stripeCustomer = t.StripeCustomerID
	}
	current, _ := features.Find(r, plan)
	var options []planOption
	for _, p := range offers(r) {
		options = append(options, planOption{Slug: p.Slug, Name: p.Name})
	}
	return inertia.Render("admin/billing/Index", inertia.Props{
		"plan":            planOption{Slug: plan, Name: current.Name},
		"offers":          options,
		"tenant_managed":  tenantManaged,
		"stripe_enabled":  payments.Enabled(paymentProvider),
		"stripe_customer": stripeCustomer,
	})
}

func Checkout(r *web.Request) *web.Response {
	form, err := r.Validate[CheckoutForm]()
	if err != nil {
		return web.Fail(err)
	}
	tenant := tenancy.From(r).Tenant
	plan, _ := offer(r, form.Plan)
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
		Metadata: map[string]string{
			"plan":        plan.Slug,
			"tenant_code": tenant.Code,
			"tenant_id":   strconv.FormatInt(tenant.ID, 10),
		},
		SuccessURL: success,
		CancelURL:  cancel,
		CustomerID: customer,
		Params: map[string]string{
			"plan":       plan.Slug,
			"price_id":   plan.StripePrice,
			"client_ref": tenant.Code,
		},
	})
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Location(result.URL)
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
