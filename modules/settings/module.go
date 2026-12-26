// Package settings is a sample “workspace settings” module for a typical admin.
package settings

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/features"
	"app/internal/module"
)

var Module = module.Module{
	Name:          "settings",
	WebMiddleware: []web.Middleware{siteTitle{}},
	Share:         shareProps,
	APIScopes: []module.APIScope{
		{Name: "settings:read", Permissions: []string{"settings.view"}},
		{Name: "settings:write", Permissions: []string{"settings.view", "settings.manage"}},
	},
	Tenant: module.Console{
		Permissions: []module.Permission{
			{Slug: "settings.view", Name: "View settings", Group: "Settings", Roles: []string{"editor"}},
			{Slug: "settings.manage", Name: "Manage settings", Group: "Settings"},
		},
		Menus: []module.MenuItem{
			{Title: "Settings", Href: "/settings", Icon: "Settings", Permission: "settings.view", Section: "Configuration", Order: 320},
		},
		Migrations: []db.Migration{
			{Name: "2026_12_01_200000_create_settings_table", Run: createSettingsTable},
		},
		Routes: routes,
		API:    apiRoutes,
		Public: publicRoutes,
	},
	Platform: module.Console{
		Permissions: []module.Permission{
			{Slug: "settings.view", Name: "View settings", Group: "Settings", Roles: []string{"viewer"}},
			{Slug: "settings.manage", Name: "Manage settings", Group: "Settings"},
		},
		Menus: []module.MenuItem{
			{Title: "Settings", Href: "/settings", Icon: "Settings", Permission: "settings.view", Section: "Configuration", Order: 320},
		},
		Routes: platformRoutes,
	},
	Demo: demo,
}

func routes(route *routing.Router) {
	route.Middleware(authz.Permission{Slug: "settings.view"}).
		Get("/settings", Edit).Name("settings.edit")
	route.Middleware(authz.Permission{Slug: "settings.manage"}).Group(func(route *routing.Router) {
		route.Put("/settings", Update).Name("settings.update")
		route.Middleware(features.Require{Flag: features.MediaProtect}).
			Put("/settings/watermark", UpdateWatermark).Name("settings.watermark.update")
	})
}

func platformRoutes(route *routing.Router) {
	route.Middleware(authz.Permission{Slug: "settings.view"}).
		Get("/settings", Edit).Name("platform.settings.edit")
	route.Middleware(authz.Permission{Slug: "settings.manage"}).
		Put("/settings", Update).Name("platform.settings.update")
}

func demo(ctx context.Context) error {
	return PutMany(ctx, map[string]string{
		KeySiteName:      "Laravel Go Admin",
		KeySupportEmail:  "support@example.com",
		KeyDefaultTz:     "UTC",
		KeyDefaultLocale: "en",
	})
}

func apiRoutes(route *routing.Router) {
	route.Middleware(authz.Permission{Slug: "settings.view"}).Group(func(route *routing.Router) {
		route.Get("/settings", APIShow)
		route.Middleware(features.Require{Flag: features.MediaProtect}).
			Get("/settings/watermark", APIShowWatermark)
	})
	route.Middleware(authz.Permission{Slug: "settings.manage"}).Group(func(route *routing.Router) {
		route.Put("/settings", APIUpdate)
		route.Middleware(features.Require{Flag: features.MediaProtect}).
			Put("/settings/watermark", APIUpdateWatermark)
	})
}
