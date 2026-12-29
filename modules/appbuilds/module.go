// Package appbuilds builds each tenant's member app from the platform console,
// or the site's own from its console with tenancy off: operators fill in the app and press build; a build computer running the
// laravel-go-admin-app project's agent takes the work over the API and sends
// the package back.
package appbuilds

import (
	"context"
	"net/http"
	"slices"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/module"
	"app/internal/tenancy"
)

const (
	permManage = "platform.app_builds.manage"
	permRun    = "platform.app_builds.run"
)

// maxPackage is the largest package a build computer may send back.
const maxPackage = 200 << 20

var permissions = []module.Permission{
	{Slug: permManage, Name: "Build member apps and download signing keys", Group: "Member apps"},
	{Slug: permRun, Name: "Run app builds (build computer)", Group: "Member apps"},
}

var Module = module.Module{
	Name:      "appbuilds",
	Listeners: []laravel.Listener{laravel.Listen(deletePackages)},
	APIScopes: []module.APIScope{{Name: "app-builds:run", Permissions: []string{permRun}}},
	SharedAPI: apiRoutes,
	Platform: module.Console{
		Permissions: permissions,
		Migrations: []db.Migration{
			{Name: "2026_12_30_100000_create_member_apps_table", Run: createMemberAppsTable},
			{Name: "2026_12_30_100100_create_app_builds_table", Run: createAppBuildsTable},
			{Name: "2026_12_30_100200_make_member_apps_tenant_nullable", Run: makeMemberAppsTenantNullable},
		},
		Routes: func(route *routing.Router) { routes(route, "/tenants/{tenant}/app", "platform.tenants.app") },
	},
	// With tenancy off there is no platform console: the site builds its own app.
	Tenant: module.Console{
		Permissions: singleSitePermissions(),
		Menus: []module.MenuItem{
			{Title: "Member app", Href: "/app", Icon: "Smartphone", Permission: permManage, When: singleSite, Section: "Configuration", Order: 325},
		},
		Routes: func(route *routing.Router) { routes(route, "/app", "app") },
	},
}

func singleSite(ctx context.Context) bool { return !tenancy.Enabled(ctx) }

func singleSitePermissions() []module.Permission {
	all := slices.Clone(permissions)
	for i := range all {
		all[i].When = singleSite
	}
	return all
}

// notForTenants hides app builds from a tenant's console: the platform builds its app.
type notForTenants struct{}

func (notForTenants) Handle(r *web.Request, next web.Next) *web.Response {
	if tenancy.ScopeOf(r) == module.Tenant && !singleSite(r) {
		return web.Abort(http.StatusNotFound)
	}
	return next(r)
}

func routes(route *routing.Router, path, name string) {
	route.Middleware(notForTenants{}, authz.Permission{Slug: permManage}).Group(func(route *routing.Router) {
		route.Get(path, Show).Name(name + ".show")
		route.Put(path, Update).Name(name + ".update")
		route.Get(path+"/signing-key", SigningKeyShow).Name(name + ".signing-key.show")
		route.Post(path+"/builds", BuildStore).Name(name + ".builds.store")
		route.Get("/app-builds/{build}/package", PackageShow).Name(name + ".package.show")
	})
}

func apiRoutes(route *routing.Router) {
	route.Middleware(notForTenants{}, authz.Permission{Slug: permRun}).Group(func(route *routing.Router) {
		route.Post("/app-builds/claim", APIClaim)
		route.Post("/app-builds/{build}/signing-key", APISigningKeyStore)
		route.Post("/app-builds/{build}/package", APIPackageStore).Limits(web.Limits{Uploads: maxPackage})
		route.Post("/app-builds/{build}/failure", APIFailureStore)
	})
}
