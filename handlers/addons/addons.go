// Package addons lets platform operators define the extras tenants can add to
// a plan at checkout.
package addons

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
	Slug        string `json:"slug" transform:"lowercase"`
	Name        string `json:"name"`
	StripePrice string `json:"stripe_price"`
	Description string `json:"description"`
	Enabled     bool   `json:"enabled"`
	Sort        int    `json:"sort"`
	addon       *models.PlanAddon
}

func (f *Form) Rules() validation.Rules {
	creating := f.addon == nil
	priced := model.Unique[models.PlanAddon]("stripe_price")
	if !creating {
		priced = priced.Ignore(f.addon.ID)
	}
	return validation.For(f,
		rule.Field(&f.Slug, rule.When(creating,
			rule.Required, rule.Max(50), rule.Regex(`^[a-z0-9]+(-[a-z0-9]+)*$`), model.Unique[models.PlanAddon](),
		)),
		rule.Field(&f.Name, rule.Required, rule.Max(100)),
		rule.Field(&f.StripePrice, rule.Required, rule.Max(100), priced, notPlanPrice, rule.Func(stripePriceKnown)),
		rule.Field(&f.Description, rule.Max(255)),
		rule.Field(&f.Sort, rule.Min(0), rule.Max(100_000)),
	)
}

// notPlanPrice keeps a price from selling as both a plan and an add-on, which
// would make webhooks ambiguous.
var notPlanPrice = rule.Func(func(ctx context.Context, field validation.Field) error {
	if features.PlanForPrice(ctx, field.String()) != "" {
		return field.Fail("This price already belongs to a plan.")
	}
	return nil
})

func stripePriceKnown(ctx context.Context, field validation.Field) error {
	id := strings.TrimSpace(field.String())
	if id == "" || !payments.CatalogPricesEnabled(ctx) {
		return nil
	}
	if _, ok := payments.LookupCatalogPrice(ctx, id); !ok {
		return field.Fail("Unknown Stripe price")
	}
	return nil
}

func (f *Form) input() actions.AddonInput {
	return actions.AddonInput{
		Slug: f.Slug, Name: f.Name, StripePrice: strings.TrimSpace(f.StripePrice),
		Description: strings.TrimSpace(f.Description), Sort: f.Sort, Enabled: f.Enabled,
	}
}

func list(r *web.Request) ([]models.PlanAddon, error) {
	return model.Query[models.PlanAddon]().OrderBy("sort").OrderBy("id").Get(r)
}

func formProps(r *web.Request, addon *models.PlanAddon, addons []models.PlanAddon) inertia.Props {
	prices := payments.CatalogPrices(r)
	if addon != nil {
		prices = payments.EnsureCatalogPrice(r, prices, addon.StripePrice)
	}
	return inertia.Props{
		"addon":             addon,
		"addons":            addons,
		"stripe_prices":     prices,
		"stripe_prices_url": payments.CatalogPricesURL(r),
	}
}

func Index(r *web.Request) *web.Response {
	addons, err := list(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("platform/addons/Index", inertia.Props{"addons": addons})
}

func Create(r *web.Request) *web.Response {
	addons, err := list(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("platform/addons/Form", formProps(r, nil, addons))
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := actions.CreateAddon(r, form.input()); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "Add-on created.")
	return web.RedirectRoute("platform.addons.index")
}

func Edit(r *web.Request) *web.Response {
	addon, err := model.FromRoute[models.PlanAddon](r, "addon")
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("platform/addons/Form", formProps(r, &addon, []models.PlanAddon{}))
}

func Update(r *web.Request) *web.Response {
	addon, err := model.FromRoute[models.PlanAddon](r, "addon")
	if err != nil {
		return web.Fail(err)
	}
	form := Form{addon: &addon}
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}
	if err := actions.UpdateAddon(r, &addon, form.input()); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "Add-on saved.")
	return web.RedirectRoute("platform.addons.index")
}

func Destroy(r *web.Request) *web.Response {
	addon, err := model.FromRoute[models.PlanAddon](r, "addon")
	if err != nil {
		return web.Fail(err)
	}
	switch err := actions.DeleteAddon(r, addon); {
	case errors.Is(err, actions.ErrAddonInUse):
		i18n.Flash(r, "error", "Tenants still have this add-on. Turn it off instead.")
	case err != nil:
		return web.Fail(err)
	default:
		i18n.Flash(r, "status", "Add-on deleted.")
	}
	return web.RedirectRoute("platform.addons.index")
}
