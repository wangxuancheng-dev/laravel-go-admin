// Package plans lets platform operators define the plans tenants can be on.
package plans

import (
	"context"
	"errors"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/internal/features"
	"app/internal/i18n"
	"app/models"
	"app/modules/payments"
)

type Form struct {
	Slug          string `json:"slug" transform:"lowercase"`
	Name          string `json:"name"`
	BasedOn       string `json:"based_on"`
	StripePrice   string `json:"stripe_price"`
	PayAmount     int64  `json:"pay_amount"`
	PayCurrency   string `json:"pay_currency" transform:"lowercase"`
	PayPeriodUnit string `json:"pay_period_unit" transform:"lowercase"`
	PayDays       int    `json:"pay_days"`
	SelfServe     bool   `json:"self_serve"`
	Sort          int    `json:"sort"`
	plan          *models.Plan
}

func (f *Form) Rules() validation.Rules {
	creating := f.plan == nil
	priced := model.Unique[models.Plan]("stripe_price")
	if !creating {
		priced = priced.Ignore(f.plan.ID)
	}
	return validation.For(f,
		rule.Field(&f.Slug, rule.When(creating,
			rule.Required, rule.Max(50), rule.Regex(`^[a-z0-9]+(-[a-z0-9]+)*$`), model.Unique[models.Plan](),
		)),
		rule.Field(&f.Name, rule.Required, rule.Max(100)),
		rule.Field(&f.BasedOn, rule.When(creating, rule.Required, knownPlan)),
		rule.Field(&f.StripePrice, rule.Max(100), rule.When(f.StripePrice != "", priced), rule.Func(f.stripePriceOK)),
		rule.Field(&f.PayAmount, rule.Min(0), rule.Max(1_000_000_000)),
		rule.Field(&f.PayCurrency, rule.Max(20), rule.When(f.PayAmount > 0, rule.Required), rule.Func(planCurrencyOK)),
		rule.Field(&f.PayPeriodUnit, rule.In("", models.PayPeriodDay, models.PayPeriodMonth, models.PayPeriodQuarter, models.PayPeriodYear)),
		rule.Field(&f.PayDays, rule.Min(0), rule.Max(3660)),
		rule.Field(&f.Sort, rule.Min(0), rule.Max(100_000)),
	)
}

var knownPlan = rule.Func(func(ctx context.Context, field validation.Field) error {
	if _, ok := features.Find(ctx, field.String()); !ok {
		return field.Fail("Choose a plan from the list.")
	}
	return nil
})

func planCurrencyOK(ctx context.Context, field validation.Field) error {
	code := strings.TrimSpace(field.String())
	if code == "" || payments.KnownCurrency(code) {
		return nil
	}
	return field.Fail("Unknown currency")
}

func (f *Form) stripePriceOK(ctx context.Context, field validation.Field) error {
	id := strings.TrimSpace(field.String())
	if id == "" || !payments.CatalogPricesEnabled(ctx) {
		return nil
	}
	price, ok := payments.LookupCatalogPrice(ctx, id)
	if !ok {
		return field.Fail("Unknown Stripe price")
	}
	if cur := strings.TrimSpace(f.PayCurrency); cur != "" && !payments.SameCurrency(cur, price.Currency) {
		return field.Fail("Currency must match the Stripe price")
	}
	return nil
}

func formProps(r *web.Request, plan *models.Plan) inertia.Props {
	prices := payments.CatalogPrices(r)
	if plan != nil {
		prices = payments.EnsureCatalogPrice(r, prices, plan.StripePrice)
	}
	return inertia.Props{
		"plan":              plan,
		"plans":             features.Catalog(r),
		"stripe_prices":     prices,
		"stripe_prices_url": payments.CatalogPricesURL(r),
	}
}

func (f *Form) input() actions.PlanInput {
	unit := models.NormalizePayPeriodUnit(f.PayPeriodUnit)
	count := 1
	if unit == models.PayPeriodDay {
		count = f.PayDays
		if count <= 0 {
			count = 30
		}
	}
	return actions.PlanInput{
		Slug: f.Slug, Name: f.Name, BasedOn: f.BasedOn,
		StripePrice: strings.TrimSpace(f.StripePrice), SelfServe: f.SelfServe, Sort: f.Sort,
		PayAmount: f.PayAmount, PayCurrency: strings.TrimSpace(f.PayCurrency),
		PayPeriodUnit: unit, PayDays: count,
	}
}

type row struct {
	models.Plan
	Tenants int `json:"tenants"`
}

func Index(r *web.Request) *web.Response {
	var rows []row
	for _, plan := range features.Catalog(r) {
		count, err := model.Query[models.Tenant]().Where("plan", "=", plan.Slug).Count(r)
		if err != nil {
			return web.Fail(err)
		}
		rows = append(rows, row{Plan: plan, Tenants: count})
	}
	return inertia.Render("platform/plans/Index", inertia.Props{"plans": rows})
}

func Create(r *web.Request) *web.Response {
	return inertia.Render("platform/plans/Form", formProps(r, nil))
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := actions.CreatePlan(r, form.input()); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "Plan created.")
	return web.RedirectRoute("platform.plans.index")
}

func Edit(r *web.Request) *web.Response {
	plan, err := model.FromRoute[models.Plan](r, "plan")
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("platform/plans/Form", formProps(r, &plan))
}

func Update(r *web.Request) *web.Response {
	plan, err := model.FromRoute[models.Plan](r, "plan")
	if err != nil {
		return web.Fail(err)
	}
	form := Form{plan: &plan}
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}
	if err := actions.UpdatePlan(r, &plan, form.input()); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "Plan saved.")
	return web.RedirectRoute("platform.plans.index")
}

func Destroy(r *web.Request) *web.Response {
	plan, err := model.FromRoute[models.Plan](r, "plan")
	if err != nil {
		return web.Fail(err)
	}
	switch err := actions.DeletePlan(r, plan); {
	case errors.Is(err, actions.ErrPlanInUse):
		i18n.Flash(r, "error", "Move this plan's tenants to another plan first.")
	case errors.Is(err, actions.ErrPlanRequired):
		i18n.Flash(r, "error", "The free plan can't be removed.")
	case err != nil:
		return web.Fail(err)
	default:
		i18n.Flash(r, "status", "Plan deleted.")
	}
	return web.RedirectRoute("platform.plans.index")
}
