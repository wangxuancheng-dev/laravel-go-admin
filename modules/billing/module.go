// Package billing is the tenant “My plan” UI: checkout and portal go through
// the payments core (Stripe is today's provider). Payment-product and wallet
// balance renewals share Renew; wallet is a named dependency for debiting.
package billing

import (
	"context"

	"go.laravel.com/routing"

	"app/authz"
	"app/internal/module"
	"app/modules/payments"
)

func init() {
	// Fail the channel notify when renewal fails so it retries; Renew is idempotent.
	payments.OnPaid(func(ctx context.Context, p payments.Payment) error {
		return Renew(ctx, payments.Paid{Payment: p})
	})
}

var Module = module.Module{
	Name:     "billing",
	Schedule: scheduledTasks(),
	Tenant: module.Console{
		Permissions: []module.Permission{
			{Slug: "billing.view", Name: "View billing", Group: "Billing", Roles: []string{"editor"}},
			{Slug: "billing.manage", Name: "Manage billing", Group: "Billing"},
		},
		Menus: []module.MenuItem{
			{Title: "Billing", Href: "/billing", Icon: "CreditCard", Permission: "billing.view", Section: "Billing", Order: 710},
			{Title: "My plan", Href: "/billing/plan", Icon: "Layers", Permission: "billing.view", Section: "Billing", Order: 720},
		},
		Routes: routes,
	},
}

func routes(route *routing.Router) {
	route.Middleware(authz.Permission{Slug: "billing.view"}).Group(func(route *routing.Router) {
		route.Get("/billing", Show).Name("billing.show")
		route.Get("/billing/plan", ShowPlan).Name("billing.plan")
		route.Get("/billing/invoices", Invoices).Name("billing.invoices")
	})
	route.Middleware(authz.Permission{Slug: "billing.manage"}).Group(func(route *routing.Router) {
		route.Post("/billing/checkout", Checkout).Name("billing.checkout")
		route.Post("/billing/portal", Portal).Name("billing.portal")
	})
}
