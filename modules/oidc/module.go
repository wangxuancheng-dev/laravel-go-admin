// Package oidc lets each workspace (and the platform console) configure a
// generic OpenID Connect identity provider (Okta, Entra ID, Keycloak, etc.)
// on the Login security page.
package oidc

import (
	"go.laravel.com/routing"

	"app/authz"
	"app/internal/features"
	"app/internal/module"
	"app/internal/tenancy"
)

var Module = module.Module{
	Name: "oidc",
	Tenant: module.Console{
		Routes:   routes,
		Sections: []module.Section{loginSection},
	},
	Platform: module.Console{
		Routes:   platformRoutes,
		Sections: []module.Section{platformLoginSection},
	},
	LoginProviders: []module.LoginProvider{workspaceLogin},
}

func routes(route *routing.Router) {
	route.Middleware(authz.Permission{Slug: "security.manage"}, features.Require{Flag: features.SSO}).Group(func(route *routing.Router) {
		route.Put("/login-security/oidc", UpdateLogin).Name("oidc.login.update")
		route.Middleware(tenancy.ThrottlePerMinute(10, "oidc-discover")).
			Post("/login-security/oidc/discover", Discover).Name("oidc.login.discover")
	})
}

func platformRoutes(route *routing.Router) {
	route.Middleware(authz.Permission{Slug: "security.manage"}).Group(func(route *routing.Router) {
		route.Put("/platform/login-security/oidc", UpdateLogin).Name("platform.oidc.login.update")
		route.Middleware(tenancy.ThrottlePerMinute(10, "platform-oidc-discover")).
			Post("/platform/login-security/oidc/discover", Discover).Name("platform.oidc.login.discover")
	})
}
