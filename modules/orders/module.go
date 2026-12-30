// Package orders is the visitor order layer on top of the payments core: an
// order is created through the public API (or a signed-in member on
// /members/orders), its collect payment carries source=order and the order's
// id, and the payment's Paid / Failed events settle it. Optional member_id
// links purchases to modules/members for the account page.
package orders

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/routing"

	"app/authz"
	"app/internal/module"
	"app/internal/tenancy"
	"app/modules/payments"
)

func init() {
	payments.OnPaid(func(ctx context.Context, p payments.Payment) error {
		return MarkPaid(ctx, payments.Paid{Payment: p})
	})
	payments.OnFailed(func(ctx context.Context, p payments.Payment) error {
		return MarkFailed(ctx, payments.Failed{Payment: p})
	})
}

var Module = module.Module{
	Name: "orders",
	Tenant: module.Console{
		Permissions: []module.Permission{
			{Slug: "orders.view", Name: "View orders", Group: "Orders"},
			{Slug: "orders.manage", Name: "Manage orders", Group: "Orders"},
		},
		Menus: []module.MenuItem{
			{Title: "Orders", Href: "/orders", Icon: "Package", Permission: "orders.view", Section: "Billing", Group: "Payments", Order: 755},
		},
		Migrations: []db.Migration{
			{Name: "2026_12_08_120000_create_orders_table", Run: createOrdersTable},
			{Name: "2026_12_30_120000_add_amount_scale_to_orders_table", Run: addAmountScaleToOrders},
		},
		Routes:        routes,
		PublicAPI:     publicAPIRoutes,
		WebhookEvents: []string{Paid{}.WebhookEvent(), Failed{}.WebhookEvent()},
	},
	Listeners: []laravel.Listener{
		laravel.Listen(MarkPaid),
		laravel.Listen(MarkFailed),
	},
}

func routes(route *routing.Router) {
	route.Middleware(authz.Permission{Slug: "orders.view"}).
		Get("/orders", Index).Name("orders.index")
	route.Middleware(authz.Permission{Slug: "orders.manage"}).
		Post("/orders/{order}/cancel", Cancel).Name("orders.cancel")
}

func publicAPIRoutes(route *routing.Router) {
	route.Middleware(tenancy.ThrottlePerMinute(60, "orders-public-api")).Group(func(route *routing.Router) {
		route.Post("/orders", PublicStore).Name("public.orders.store")
		route.Get("/orders/{number}", PublicShow).Name("public.orders.show")
	})
}
