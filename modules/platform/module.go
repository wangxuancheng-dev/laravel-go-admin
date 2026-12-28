// Package platform registers the platform console's tenant management.
package platform

import (
	"go.laravel.com/routing"

	"app/authz"
	"app/handlers/addons"
	"app/handlers/entitlements"
	"app/handlers/impersonation"
	"app/handlers/invites"
	"app/handlers/operationretries"
	"app/handlers/plans"
	"app/handlers/platformdashboard"
	"app/handlers/platformops"
	"app/handlers/scheduledtasks"
	"app/handlers/servermonitor"
	"app/handlers/tenantbackups"
	"app/handlers/tenantdatabases"
	"app/handlers/tenantdomains"
	"app/handlers/tenantmigrationbatches"
	"app/handlers/tenantoperations"
	"app/handlers/tenantplans"
	"app/handlers/tenantprobes"
	"app/handlers/tenants"
	"app/handlers/tenantstorage"
	"app/handlers/tenantsuspensions"
	"app/internal/module"
	"app/models"
)

var Module = module.Module{
	Name: "platform",
	Platform: module.Console{
		Notifications: []string{models.NotifyOperationFailed, models.NotifyServerProblem},
		GroupAlerts:   []string{models.NotifyOperationFailed, models.NotifyServerProblem},
		Permissions: []module.Permission{
			{Slug: "platform.tenants.view", Name: "View tenants", Group: "Tenants", Roles: []string{"viewer"}},
			{Slug: "platform.tenants.manage", Name: "Manage tenants", Group: "Tenants"},
		},
		Menus: []module.MenuItem{
			{Title: "Dashboard", Href: "/dashboard", Icon: "LayoutDashboard", Permission: "platform.tenants.view", Order: 100},
			{Title: "Tenants", Href: "/tenants", Icon: "Building2", Permission: "platform.tenants.view", Section: "Tenants", Order: 200},
			{Title: "Operations", Href: "/operations", Icon: "Activity", Permission: "platform.tenants.view", Section: "Tenants", Order: 205},
			{Title: "Scheduled tasks", Href: "/scheduled-tasks", Icon: "Clock", Permission: "platform.tenants.view", Group: "System", Order: 640},
			{Title: "Maintenance", Href: "/ops", Icon: "Terminal", Permission: "platform.tenants.view", Group: "System", Order: 642},
			{Title: "Plans", Href: "/plans", Icon: "Package", Permission: "platform.tenants.manage", Section: "Tenants", Order: 208},
			{Title: "Add-ons", Href: "/addons", Icon: "Package", Permission: "platform.tenants.manage", Section: "Tenants", Order: 209},
			{Title: "Entitlements", Href: "/entitlements", Icon: "Layers", Permission: "platform.tenants.manage", Section: "Tenants", Order: 210},
		},
		Routes: routes,
	},
}

func routes(route *routing.Router) {
	route.Middleware(authz.Permission{Slug: "platform.tenants.view"}).Group(func(route *routing.Router) {
		route.Get("/dashboard", platformdashboard.Show).Name("platform.dashboard")
		route.Get("/tenants", tenants.Index).Name("platform.tenants.index")
		route.Get("/tenants/export", tenants.Export).Name("platform.tenants.export")
		route.Get("/operations", tenantoperations.Index).Name("platform.operations.index")
		route.Get("/scheduled-tasks", scheduledtasks.Index).Name("platform.scheduled-tasks.index")
		route.Get("/scheduled-tasks/{name}", scheduledtasks.Show).Name("platform.scheduled-tasks.show")
		route.Get("/ops", platformops.Index).Name("platform.ops.index")
	})

	route.Middleware(authz.Permission{Slug: "platform.tenants.manage"}).Group(func(route *routing.Router) {
		route.Post("/ops/self-check", platformops.SelfCheck).Name("platform.ops.self-check")
		route.Put("/ops/servers", servermonitor.Update).Name("platform.ops.servers.update")
		route.Post("/ops/{action}", platformops.Run).Name("platform.ops.run")

		route.Get("/entitlements", entitlements.Edit).Name("platform.entitlements.edit")
		route.Put("/entitlements", entitlements.Update).Name("platform.entitlements.update")
		route.Get("/plans", plans.Index).Name("platform.plans.index")
		route.Get("/plans/create", plans.Create).Name("platform.plans.create")
		route.Post("/plans", plans.Store).Name("platform.plans.store")
		route.Get("/plans/{plan}/edit", plans.Edit).Name("platform.plans.edit")
		route.Put("/plans/{plan}", plans.Update).Name("platform.plans.update")
		route.Delete("/plans/{plan}", plans.Destroy).Name("platform.plans.destroy")
		route.Get("/addons", addons.Index).Name("platform.addons.index")
		route.Get("/addons/create", addons.Create).Name("platform.addons.create")
		route.Post("/addons", addons.Store).Name("platform.addons.store")
		route.Get("/addons/{addon}/edit", addons.Edit).Name("platform.addons.edit")
		route.Put("/addons/{addon}", addons.Update).Name("platform.addons.update")
		route.Delete("/addons/{addon}", addons.Destroy).Name("platform.addons.destroy")
		route.Get("/tenants/create", tenants.Create).Name("platform.tenants.create")
		route.Post("/tenants", tenants.Store).Name("platform.tenants.store")
		route.Put("/tenants/{tenant}", tenants.Update).Name("platform.tenants.update")
		route.Put("/tenants/{tenant}/domains/{domain}", tenantdomains.Update).Name("platform.tenants.domains.update")
		route.Post("/tenants/{tenant}/domains/{domain}/verify", tenantdomains.Verify).Name("platform.tenants.domains.verify")
		route.Post("/tenants/{tenant}/operations", tenantoperations.Store).Name("platform.tenants.operations.store")
		route.Get("/tenants/{tenant}/backups/{backup}/download", tenantbackups.Download).Name("platform.tenants.backups.download")
		route.Post("/tenant-migrations", tenantmigrationbatches.Store).Name("platform.tenant-migrations.store")
		route.Post("/tenants/{tenant}/suspension", tenantsuspensions.Store).Name("platform.tenants.suspension.store")
		route.Delete("/tenants/{tenant}/suspension", tenantsuspensions.Destroy).Name("platform.tenants.suspension.destroy")
		route.Post("/tenants/{tenant}/probe", tenantprobes.Store).Name("platform.tenants.probe.store")
		route.Put("/tenants/{tenant}/database", tenantdatabases.Update).Name("platform.tenants.database.update")
		route.Put("/tenants/{tenant}/storage", tenantstorage.Update).Name("platform.tenants.storage.update")
		route.Delete("/tenants/{tenant}/storage", tenantstorage.Destroy).Name("platform.tenants.storage.destroy")
		route.Post("/tenants/{tenant}/storage/probe", tenantstorage.Probe).Name("platform.tenants.storage.probe")
		route.Post("/operations/{operation}/retry", operationretries.Store).Name("platform.operations.retry.store")
		route.Post("/scheduled-tasks/{name}/run", scheduledtasks.Run).Name("platform.scheduled-tasks.run")
		route.Put("/tenants/{tenant}/plan", tenantplans.Update).Name("platform.tenants.plan.update")
		route.Post("/tenants/{tenant}/impersonation", impersonation.Store).Name("platform.tenants.impersonation.store")
		route.Post("/tenants/{tenant}/invites", invites.Store).Name("platform.tenants.invites.store")
		route.Delete("/tenants/{tenant}/invites/{invite}", invites.Destroy).Name("platform.tenants.invites.destroy")
	})

	route.Middleware(authz.Permission{Slug: "platform.tenants.view"}).
		Get("/tenants/{tenant}", tenants.Show).Name("platform.tenants.show")
}
