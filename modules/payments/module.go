package payments

import (
	"go.laravel.com/db"
	"go.laravel.com/routing"

	"app/authz"
	"app/internal/module"
	"app/internal/tenancy"
	appmw "app/middleware"
)

// Module is the foundation payment core: records, products, credentials,
// tenant grants and collect methods. Provider plugins register through
// module.PaymentProviders.
var Module = module.Module{
	Name: "payments",
	// Signed provider callbacks: web stack (tenancy) but no CSRF / IP allowlist.
	CSRFExcept: []string{
		"stripe/webhook",
		"payments/*/notify",
		"payments/*/payout/notify",
		"payments/*/payout/confirm",
	},
	OpenWeb:         openWebRoutes,
	Share:           shareProps,
	Schedule:        scheduledTasks(),
	TenantSchedules: []module.TenantSchedule{dailyStatements},
	Tenant: module.Console{
		Permissions: []module.Permission{
			{Slug: "payments.view", Name: "View payments", Group: "Payments", Roles: []string{"editor"}},
			{Slug: "payments.manage", Name: "Manage payments", Group: "Payments"},
		},
		Menus: []module.MenuItem{
			{Title: "Payments", Href: "/payments", Icon: "Receipt", Permission: "payments.view", Section: "Billing", Group: "Payments", Order: 725},
			{Title: "Statements", Href: "/payments/statements", Icon: "FileText", Permission: "payments.view", Section: "Billing", Group: "Payments", Order: 727},
			{Title: "Credentials", Href: "/payments/credentials", Icon: "KeyRound", Permission: "payments.view", Section: "Billing", Group: "Payments", Order: 730},
			{Title: "Products", Href: "/payments/products", Icon: "CreditCard", Permission: "payments.view", Section: "Billing", Group: "Payments", Order: 740},
			{Title: "Collect methods", Href: "/payments/collect-methods", Icon: "Wallet", Permission: "payments.manage", Section: "Billing", Group: "Payments", Order: 750},
		},
		Migrations: []db.Migration{
			{Name: "2026_12_08_100000_create_payments_table", Run: createPaymentsTable},
			{Name: "2026_12_08_100100_create_payouts_table", Run: createPayoutsTable},
			{Name: "2026_12_08_100200_create_payment_credentials_table", Run: createPaymentCredentialsTable},
			{Name: "2026_12_08_100300_create_payment_products_table", Run: createPaymentProductsTable},
			{Name: "2026_12_08_100400_create_collect_methods_table", Run: createCollectMethodsTable},
			{Name: "2026_12_08_110000_create_payment_refunds_table", Run: createPaymentRefundsTable},
			{Name: "2026_12_27_120000_add_hooks_due_to_payments", Run: addHooksDue},
		},
		Notifications: []string{NotifyStatement},
		GroupAlerts:   []string{NotifyStatement},
		Routes:        tenantRoutes,
		Public:        publicRoutes,
		PublicAPI:     publicAPIRoutes,
	},
	Platform: module.Console{
		Permissions: []module.Permission{
			{Slug: "payments.view", Name: "View payments", Group: "Payments"},
			{Slug: "payments.manage", Name: "Manage payments", Group: "Payments"},
		},
		Menus: []module.MenuItem{
			{Title: "Credentials", Href: "/payments/credentials", Icon: "KeyRound", Permission: "payments.view", Section: "Billing", Group: "Payments", Order: 730},
			{Title: "Products", Href: "/payments/products", Icon: "CreditCard", Permission: "payments.view", Section: "Billing", Group: "Payments", Order: 740},
			{Title: "Bank codes", Href: "/payments/banks", Icon: "Building2", Permission: "payments.view", Section: "Billing", Group: "Payments", Order: 760},
		},
		Migrations: []db.Migration{
			{Name: "2026_12_08_100500_create_tenant_payment_products_table", Run: createTenantPaymentProductsTable},
		},
		Routes: platformRoutes,
	},
	Demo: SeedDemo,
}

func tenantRoutes(route *routing.Router) {
	route.Middleware(authz.Permission{Slug: "payments.view"}).Group(func(route *routing.Router) {
		route.Get("/payments", PaymentIndex).Name("payments.index")
		route.Get("/payments/statements", StatementShow).Name("payments.statements")
		route.Get("/payments/credentials", CredentialIndex).Name("payments.credentials.index")
		route.Get("/payments/products", ProductIndex).Name("payments.products.index")
		route.Get("/payments/collect-methods", CollectMethodIndex).Name("payments.collect-methods.index")
	})
	route.Middleware(authz.Permission{Slug: "payments.manage"}).Group(func(route *routing.Router) {
		route.Post("/payments/{payment}/refund", RefundStore).Name("payments.refund")
		route.Post("/payments/reconcile", ReconcileStore).Name("payments.reconcile")
		route.Post("/payments/statements", StatementStore).Name("payments.statements.store")
		route.Put("/payments/statements/daily", DailyStatementsUpdate).Name("payments.statements.daily")
		route.Post("/payments/credentials", CredentialStore).Name("payments.credentials.store")
		route.Put("/payments/credentials/{credential}", CredentialUpdate).Name("payments.credentials.update")
		route.Delete("/payments/credentials/{credential}", CredentialDestroy).Name("payments.credentials.destroy")
		route.Post("/payments/products", ProductStore).Name("payments.products.store")
		route.Put("/payments/products/{product}", ProductUpdate).Name("payments.products.update")
		route.Delete("/payments/products/{product}", ProductDestroy).Name("payments.products.destroy")
		route.Put("/payments/collect-methods", CollectMethodUpdate).Name("payments.collect-methods.update")
	})
}

func platformRoutes(route *routing.Router) {
	route.Middleware(authz.Permission{Slug: "payments.view"}).Group(func(route *routing.Router) {
		route.Get("/payments/credentials", CredentialIndex).Name("platform.payments.credentials.index")
		route.Get("/payments/products", ProductIndex).Name("platform.payments.products.index")
		route.Get("/payments/banks", BankIndex).Name("platform.payments.banks.index")
		route.Get("/payments/tenants/{tenant}/products", TenantGrantIndex).Name("platform.payments.tenants.products.index")
	})
	route.Middleware(authz.Permission{Slug: "payments.manage"}).Group(func(route *routing.Router) {
		route.Post("/payments/credentials", CredentialStore).Name("platform.payments.credentials.store")
		route.Put("/payments/credentials/{credential}", CredentialUpdate).Name("platform.payments.credentials.update")
		route.Delete("/payments/credentials/{credential}", CredentialDestroy).Name("platform.payments.credentials.destroy")
		route.Post("/payments/products", ProductStore).Name("platform.payments.products.store")
		route.Put("/payments/products/{product}", ProductUpdate).Name("platform.payments.products.update")
		route.Delete("/payments/products/{product}", ProductDestroy).Name("platform.payments.products.destroy")
		route.Put("/payments/tenants/{tenant}/products", TenantGrantUpdate).Name("platform.payments.tenants.products.update")
	})
}

func openWebRoutes(route *routing.Router) {
	// Providers call from their own addresses; callbacks are authenticated by signature.
	route.Post("/payments/{provider}/notify", Notify).Name("payments.notify")
	route.Post("/payments/{provider}/payout/notify", NotifyPayout).Name("payments.payout.notify")
	route.Post("/payments/{provider}/payout/confirm", ConfirmPayout).Name("payments.payout.confirm")
	// Historical Stripe dashboard URL; same handler as /payments/stripe/notify.
	route.Post("/stripe/webhook", NotifyStripe).Name("stripe.webhook")
}

func publicRoutes(route *routing.Router) {
	route.Middleware(appmw.NoIndex{}, tenancy.ThrottlePerMinute(60, "payments-public")).Group(func(route *routing.Router) {
		route.Get("/pay", PublicPayShow).Name("public.payments.show")
	})
}

func publicAPIRoutes(route *routing.Router) {
	route.Middleware(tenancy.ThrottlePerMinute(60, "payments-public-api")).Group(func(route *routing.Router) {
		route.Get("/payments/methods", PublicMethodIndex).Name("public.payments.methods")
		route.Post("/payments/collect", PublicCollectStore).Name("public.payments.collect")
	})
}
