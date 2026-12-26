package privacy

import (
	"go.laravel.com/routing"

	"app/authz"
	"app/internal/module"
)

var Module = module.Module{
	Name: "privacy",
	APIScopes: []module.APIScope{
		{Name: "privacy:reveal", Permissions: []string{PermReveal}},
	},
	Tenant: module.Console{
		Permissions: []module.Permission{
			{Slug: PermReveal, Name: "View masked personal data", Group: "Privacy"},
		},
		Routes:   routes,
		Sections: []module.Section{settingsSection},
	},
}

func routes(route *routing.Router) {
	route.Middleware(authz.Permission{Slug: PermReveal}).
		Post("/privacy/reveals", RevealStore).Name("privacy.reveals.store")
	// Turning this off lifts a safeguard, so it takes the security permission too.
	route.Middleware(authz.Permission{Slug: "settings.manage"}, authz.Permission{Slug: "security.manage"}).
		Put("/settings/privacy", UpdateSettings).Name("privacy.settings.update")
}
