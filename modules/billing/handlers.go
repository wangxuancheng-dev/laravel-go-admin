package billing

import (
	"context"
	"net/url"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/handlers/entitlements"
	"app/internal/features"
	"app/internal/stripebilling"
	"app/internal/tenancy"
)

func ShowPlan(r *web.Request) *web.Response {
	return entitlements.ShowMine(r)
}

type CheckoutForm struct {
	Plan string `json:"plan" transform:"lowercase"`
}

func (f *CheckoutForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Plan, rule.Required, rule.In("pro", "enterprise"), rule.Func(checkoutOK)),
	)
}

func checkoutOK(ctx context.Context, field validation.Field) error {
	if !tenancy.Enabled(ctx) || tenancy.From(ctx).Tenant == nil {
		return field.Fail("Billing requires tenancy")
	}
	cfg := stripebilling.FromEnv()
	if !cfg.Enabled() {
		return field.Fail("Stripe billing is not configured")
	}
	plan := field.String()
	if plan != "" && cfg.PriceForPlan(plan) == "" {
		return field.Fail("Unknown plan price")
	}
	return nil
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
	plan := "free"
	var stripeCustomer *string
	tenantManaged := tenancy.Enabled(r) && tenancy.From(r).Tenant != nil
	if t := tenancy.From(r).Tenant; t != nil {
		plan = t.EffectivePlan(date.Now(r))
		stripeCustomer = t.StripeCustomerID
	}
	cfg := stripebilling.FromEnv()
	return inertia.Render("admin/billing/Index", inertia.Props{
		"plan":            plan,
		"plans":           features.Plans(),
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
	price := cfg.PriceForPlan(form.Plan)
	customer := ""
	if tenant.StripeCustomerID != nil {
		customer = *tenant.StripeCustomerID
	}
	success := cfg.SuccessURL
	cancel := cfg.CancelURL
	if success == "" {
		success = r.FullURLWithQuery(url.Values{"status": {"success"}})
	}
	if cancel == "" {
		cancel = r.FullURL()
	}
	session, err := stripebilling.CreateCheckout(r, cfg, customer, price, tenant.Code, success, cancel)
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect(session.URL)
}

func Portal(r *web.Request) *web.Response {
	if _, err := r.Validate[PortalForm](); err != nil {
		return web.Fail(err)
	}
	tenant := tenancy.From(r).Tenant
	cfg := stripebilling.FromEnv()
	returnURL := cfg.SuccessURL
	if returnURL == "" {
		returnURL = r.FullURL()
	}
	session, err := stripebilling.CreatePortal(r, cfg, *tenant.StripeCustomerID, returnURL)
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect(session.URL)
}
