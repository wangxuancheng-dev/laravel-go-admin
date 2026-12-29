// Package appbuilds builds each tenant's member app from the platform console:
// operators fill in the app and press build; a build computer running the
// laravel-go-admin-app project's agent takes the work over the API and sends
// the package back.
package appbuilds

import (
	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/module"
)

const (
	permManage = "platform.app_builds.manage"
	permRun    = "platform.app_builds.run"
)

// maxPackage is the largest package a build computer may send back.
const maxPackage = 200 << 20

var Module = module.Module{
	Name:      "appbuilds",
	Listeners: []laravel.Listener{laravel.Listen(deletePackages)},
	APIScopes: []module.APIScope{{Name: "app-builds:run", Permissions: []string{permRun}}},
	Platform: module.Console{
		Permissions: []module.Permission{
			{Slug: permManage, Name: "Build member apps and download signing keys", Group: "Member apps"},
			{Slug: permRun, Name: "Run app builds (build computer)", Group: "Member apps"},
		},
		Migrations: []db.Migration{
			{Name: "2026_12_30_100000_create_member_apps_table", Run: createMemberAppsTable},
			{Name: "2026_12_30_100100_create_app_builds_table", Run: createAppBuildsTable},
		},
		Routes: routes,
		API:    apiRoutes,
	},
}

func routes(route *routing.Router) {
	route.Middleware(authz.Permission{Slug: permManage}).Group(func(route *routing.Router) {
		route.Get("/tenants/{tenant}/app", Show).Name("platform.tenants.app.show")
		route.Put("/tenants/{tenant}/app", Update).Name("platform.tenants.app.update")
		route.Get("/tenants/{tenant}/app/signing-key", SigningKeyShow).Name("platform.tenants.app.signing-key.show")
		route.Post("/tenants/{tenant}/app/builds", BuildStore).Name("platform.tenants.app.builds.store")
		route.Get("/app-builds/{build}/package", PackageShow).Name("platform.app-builds.package.show")
	})
}

func apiRoutes(route *routing.Router) {
	route.Middleware(authz.Permission{Slug: permRun}).Group(func(route *routing.Router) {
		route.Post("/app-builds/claim", APIClaim)
		route.Post("/app-builds/{build}/signing-key", APISigningKeyStore)
		route.Post("/app-builds/{build}/package", APIPackageStore).Limits(web.Limits{Uploads: maxPackage})
		route.Post("/app-builds/{build}/failure", APIFailureStore)
	})
}
