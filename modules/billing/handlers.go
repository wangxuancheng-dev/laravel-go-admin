package billing

import (
	"cmp"
	"context"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/handlers/entitlements"
	"app/internal/features"
	"app/internal/stripebilling"
	"app/internal/tenancy"
	"app/models"
)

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
	cfg := stripebilling.FromEnv()
	if !cfg.Enabled() {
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
	if !stripebilling.FromEnv().Enabled() {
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
	cfg := stripebilling.FromEnv()
	current, _ := features.Find(r, plan)
	var options []planOption
	for _, p := range offers(r) {
		options = append(options, planOption{Slug: p.Slug, Name: p.Name})
	}
	return inertia.Render("admin/billing/Index", inertia.Props{
		"plan":            planOption{Slug: plan, Name: current.Name},
		"offers":          options,
		"tenant_managed":  tenantManaged,
		"stripe_enabled":  cfg.Enabled(),
		"stripe_customer": stripeCustomer,
	})
}

func Checkout(r *web.Request) *web.Response {
	form, err := r.Validate[CheckoutForm]()
	if err != nil {
		return web.Fail(err)
	}
	cfg := stripebilling.FromEnv()
	tenant := tenancy.From(r).Tenant
	plan, _ := offer(r, form.Plan)
	customer := ""
	if tenant.StripeCustomerID != nil {
		customer = *tenant.StripeCustomerID
	}
	success := cmp.Or(cfg.SuccessURL, billingURL(r)+"?status=success")
	cancel := cmp.Or(cfg.CancelURL, billingURL(r))
	session, err := stripebilling.CreateCheckout(r, cfg, customer, plan.Slug, plan.StripePrice, tenant.Code, success, cancel)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Location(session.URL)
}

func Portal(r *web.Request) *web.Response {
	if _, err := r.Validate[PortalForm](); err != nil {
		return web.Fail(err)
	}
	tenant := tenancy.From(r).Tenant
	cfg := stripebilling.FromEnv()
	session, err := stripebilling.CreatePortal(r, cfg, *tenant.StripeCustomerID, cmp.Or(cfg.SuccessURL, billingURL(r)))
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Location(session.URL)
}

// billingURL is where Stripe sends the browser back to: the billing page, not
// the POST-only endpoint that started the visit.
func billingURL(r *web.Request) string {
	return r.Root() + tenancy.Path(r, "/billing")
}
