// Package core registers the built-in pages: the tenant dashboard, and users,
// roles and operation logs in both consoles. Their handlers live under handlers/.
package core

import (
	"go.laravel.com/routing"

	"app/authz"
	"app/handlers/apiclients"
	"app/handlers/apitokens"
	"app/handlers/dashboard"
	"app/handlers/operationlogs"
	"app/handlers/roles"
	"app/handlers/usage"
	"app/handlers/users"
	"app/internal/module"
)

var accountPermissions = []module.Permission{
	{Slug: "users.view", Name: "View users", Group: "Users"},
	{Slug: "users.manage", Name: "Manage users", Group: "Users"},
	{Slug: "roles.view", Name: "View roles", Group: "Roles"},
	{Slug: "roles.manage", Name: "Manage roles", Group: "Roles"},
	{Slug: "logs.view", Name: "View operation logs", Group: "System"},
	{Slug: "api.manage", Name: "Manage API tokens and clients", Group: "API"},
	{Slug: "usage.view", Name: "View usage", Group: "API"},
}

var Module = module.Module{
	Name: "core",
	Tenant: module.Console{
		Roles: []module.Role{{Slug: "editor", Name: "Editor", Description: "Manage content"}},
		Permissions: append([]module.Permission{
			{Slug: "dashboard.view", Name: "View dashboard", Group: "Dashboard", Roles: []string{"editor"}},
		}, accountPermissions...),
		Menus: append([]module.MenuItem{
			{Title: "Dashboard", Href: "/dashboard", Icon: "LayoutDashboard", Permission: "dashboard.view"},
		}, accountMenus("")...),
		Routes: func(route *routing.Router) {
			route.Middleware(authz.Permission{Slug: "dashboard.view"}).
				Get("/dashboard", dashboard.Show).Name("dashboard")
			accountRoutes(route, "", "")
		},
	},
	Platform: module.Console{
		Roles:       []module.Role{{Slug: "viewer", Name: "Viewer", Description: "Read-only platform access"}},
		Permissions: accountPermissions,
		Menus:       accountMenus("/platform"),
		Routes: func(route *routing.Router) {
			accountRoutes(route, "/platform", "platform.")
		},
	},
}

func accountMenus(prefix string) []module.MenuItem {
	return []module.MenuItem{
		{Title: "Users", Href: prefix + "/users", Icon: "Users", Permission: "users.view"},
		{Title: "Roles", Href: prefix + "/roles", Icon: "Shield", Permission: "roles.view"},
		{Title: "API tokens", Href: prefix + "/api-tokens", Icon: "KeyRound", Permission: "api.manage"},
		{Title: "API clients", Href: prefix + "/api-clients", Icon: "Cable", Permission: "api.manage"},
		{Title: "Usage", Href: prefix + "/usage", Icon: "ChartColumn", Permission: "usage.view"},
		{Title: "Operation logs", Href: prefix + "/operation-logs", Icon: "ScrollText", Permission: "logs.view"},
	}
}

// accountRoutes registers the same handlers in each console; they redirect
// with tenancy.Path, so the console decides the prefix.
func accountRoutes(route *routing.Router, prefix, name string) {
	route.Middleware(authz.Permission{Slug: "users.view"}).
		Get(prefix+"/users", users.Index).Name(name + "users.index")
	route.Middleware(authz.Permission{Slug: "users.manage"}).Group(func(route *routing.Router) {
		route.Get(prefix+"/users/create", users.Create).Name(name + "users.create")
		route.Post(prefix+"/users", users.Store).Name(name + "users.store")
		route.Get(prefix+"/users/{user}/edit", users.Edit).Name(name + "users.edit")
		route.Put(prefix+"/users/{user}", users.Update).Name(name + "users.update")
		route.Delete(prefix+"/users/{user}", users.Destroy).Name(name + "users.destroy")
	})

	route.Middleware(authz.Permission{Slug: "roles.view"}).
		Get(prefix+"/roles", roles.Index).Name(name + "roles.index")
	route.Middleware(authz.Permission{Slug: "roles.manage"}).Group(func(route *routing.Router) {
		route.Get(prefix+"/roles/create", roles.Create).Name(name + "roles.create")
		route.Post(prefix+"/roles", roles.Store).Name(name + "roles.store")
		route.Get(prefix+"/roles/{role}/edit", roles.Edit).Name(name + "roles.edit")
		route.Put(prefix+"/roles/{role}", roles.Update).Name(name + "roles.update")
		route.Delete(prefix+"/roles/{role}", roles.Destroy).Name(name + "roles.destroy")
	})

	route.Middleware(authz.Permission{Slug: "api.manage"}).Group(func(route *routing.Router) {
		route.Get(prefix+"/api-tokens", apitokens.Index).Name(name + "api-tokens.index")
		route.Post(prefix+"/api-tokens", apitokens.StoreForSession).Name(name + "api-tokens.store")
		route.Delete(prefix+"/api-tokens/{token}", apitokens.DestroyOne).Name(name + "api-tokens.destroy")
		route.Get(prefix+"/api-clients", apiclients.Index).Name(name + "api-clients.index")
		route.Post(prefix+"/api-clients", apiclients.Store).Name(name + "api-clients.store")
		route.Delete(prefix+"/api-clients/{client}", apiclients.Destroy).Name(name + "api-clients.destroy")
	})

	route.Middleware(authz.Permission{Slug: "usage.view"}).
		Get(prefix+"/usage", usage.Show).Name(name + "usage.show")

	route.Middleware(authz.Permission{Slug: "logs.view"}).
		Get(prefix+"/operation-logs", operationlogs.Index).Name(name + "logs.index")
}
