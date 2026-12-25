// Package members is tenant customer accounts with visitor sign-in. It depends
// on orders so a signed-in member can place and list purchases on /members/account.
package members

import (
	"go.laravel.com/db"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/features"
	"app/internal/module"
)

// Feature is the plan entitlement that turns the module on for a tenant.
const Feature = "members"

// Limit caps how many member records a tenant's plan allows.
const Limit = "members_records"

var Module = module.Module{
	Name:     "members",
	Features: []module.Feature{{Slug: Feature, Name: "Members", Tiers: []string{"free", "pro", "enterprise"}}},
	Limits: []module.Limit{
		{Slug: Limit, Name: "Members", Tiers: map[string]int{"free": 100, "pro": 10_000}, Used: count},
	},
	WebMiddleware: []web.Middleware{LoadSession{}},
	Share:         shareProps,
	Tenant: module.Console{
		Permissions: []module.Permission{
			{Slug: "members.view", Name: "View members", Group: "Members", Roles: []string{"editor"}},
			{Slug: "members.manage", Name: "Manage members", Group: "Members"},
		},
		Menus: []module.MenuItem{
			{Title: "Members", Href: "/members", Icon: "Users", Permission: "members.view", Feature: Feature, Section: "Billing", Order: 722},
		},
		Migrations: []db.Migration{
			{Name: "2026_12_08_140000_create_members_table", Run: createMemberTable},
		},
		Routes: routes,
		API:    apiRoutes,
		Public: publicRoutes,
	},
}

func publicRoutes(route *routing.Router) {
	route.Middleware(features.Require{Flag: Feature}).Group(func(route *routing.Router) {
		route.Middleware(RedirectIfAuthenticated{}).Group(func(route *routing.Router) {
			route.Get("/members/login", LoginCreate).Name("public.members.login")
			route.Post("/members/login", LoginStore).Name("public.members.login.store")
			route.Get("/members/register", RegisterCreate).Name("public.members.register")
			route.Post("/members/register", RegisterStore).Name("public.members.register.store")
			route.Get("/members/forgot-password", ForgotCreate).Name("public.members.password.request")
			route.Post("/members/forgot-password", ForgotStore).Name("public.members.password.email")
			route.Get("/members/reset-password/{token}", ResetCreate).Name("public.members.password.reset")
			route.Post("/members/reset-password", ResetStore).Name("public.members.password.update")
			route.Post("/members/phone/code", PhoneCodeStore).Name("public.members.phone.code")
			route.Post("/members/phone/login", PhoneLoginStore).Name("public.members.phone.login")
		})
		// Signed email link may be opened while logged out; still lands in a session after verify.
		route.Get("/members/verify-email/{token}", VerifyEmail).Name("public.members.verification.verify")
		route.Get("/members/email/{token}", EmailConfirm).Name("public.members.email.confirm")
		route.Middleware(Authenticate{}).Group(func(route *routing.Router) {
			route.Get("/members/verify-email", VerifyNotice).Name("public.members.verification.notice")
			route.Post("/members/verify-email", VerifyResend).Name("public.members.verification.send")
			route.Post("/members/logout", LogoutStore).Name("public.members.logout")
			route.Middleware(RequireVerified{}).Group(func(route *routing.Router) {
				route.Get("/members/account", AccountShow).Name("public.members.account")
				route.Put("/members/account", AccountUpdate).Name("public.members.account.update")
				route.Put("/members/account/email", EmailUpdate).Name("public.members.email.update")
				route.Post("/members/account/phone/code", AccountPhoneCodeStore).Name("public.members.account.phone.code")
				route.Put("/members/account/phone", AccountPhoneUpdate).Name("public.members.account.phone.update")
				route.Get("/members/orders", OrdersIndex).Name("public.members.orders")
				route.Get("/members/orders/{number}", OrderShow).Name("public.members.orders.show")
				route.Post("/members/orders", OrderStore).Name("public.members.orders.store")
			})
		})
	})
}

func routes(route *routing.Router) {
	route.Middleware(features.Require{Flag: Feature}).Group(webRoutes)
}

func webRoutes(route *routing.Router) {
	route.Middleware(authz.Permission{Slug: "members.view"}).
		Get("/members", Index).Name("members.index")
	route.Middleware(authz.Permission{Slug: "members.manage"}).Group(func(route *routing.Router) {
		route.Post("/members", Store).Name("members.store")
		route.Put("/members/{member}", Update).Name("members.update")
		route.Delete("/members/{member}", Destroy).Name("members.destroy")
	})
}

func apiRoutes(route *routing.Router) {
	route.Middleware(features.Require{Flag: Feature}).Group(featureAPIRoutes)
}

func featureAPIRoutes(route *routing.Router) {
	route.Middleware(authz.Permission{Slug: "members.view"}).Group(func(route *routing.Router) {
		route.Get("/members", APIIndex)
		route.Get("/members/{member}", APIShow)
	})
	route.Middleware(authz.Permission{Slug: "members.manage"}).Group(func(route *routing.Router) {
		route.Post("/members", APIStore)
		route.Put("/members/{member}", APIUpdate)
		route.Delete("/members/{member}", APIDestroy)
	})
}
