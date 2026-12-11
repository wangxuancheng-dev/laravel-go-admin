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
		Notifications: []string{models.NotifyOperationFailed},
		GroupAlerts:   []string{models.NotifyOperationFailed},
		Permissions: []module.Permission{
			{Slug: "platform.tenants.view", Name: "View tenants", Group: "Tenants", Roles: []string{"viewer"}},
			{Slug: "platform.tenants.manage", Name: "Manage tenants", Group: "Tenants"},
		},
		Menus: []module.MenuItem{
			{Title: "Dashboard", Href: "/platform/dashboard", Icon: "LayoutDashboard", Permission: "platform.tenants.view", Order: 100},
			{Title: "Tenants", Href: "/platform/tenants", Icon: "Building2", Permission: "platform.tenants.view", Section: "Tenants", Order: 200},
			{Title: "Operations", Href: "/platform/operations", Icon: "Activity", Permission: "platform.tenants.view", Section: "Tenants", Order: 205},
			{Title: "Scheduled tasks", Href: "/platform/scheduled-tasks", Icon: "Clock", Permission: "platform.tenants.view", Group: "System", Order: 640},
			{Title: "Maintenance", Href: "/platform/ops", Icon: "Terminal", Permission: "platform.tenants.view", Group: "System", Order: 642},
			{Title: "Plans", Href: "/platform/plans", Icon: "Package", Permission: "platform.tenants.manage", Section: "Tenants", Order: 208},
			{Title: "Add-ons", Href: "/platform/addons", Icon: "Package", Permission: "platform.tenants.manage", Section: "Tenants", Order: 209},
			{Title: "Entitlements", Href: "/platform/entitlements", Icon: "Layers", Permission: "platform.tenants.manage", Section: "Tenants", Order: 210},
		},
		Routes: routes,
	},
}

func routes(route *routing.Router) {
	route.Middleware(authz.Permission{Slug: "platform.tenants.view"}).Group(func(route *routing.Router) {
		route.Get("/platform/dashboard", platformdashboard.Show).Name("platform.dashboard")
		route.Get("/platform/tenants", tenants.Index).Name("platform.tenants.index")
		route.Get("/platform/tenants/export", tenants.Export).Name("platform.tenants.export")
		route.Get("/platform/operations", tenantoperations.Index).Name("platform.operations.index")
		route.Get("/platform/scheduled-tasks", scheduledtasks.Index).Name("platform.scheduled-tasks.index")
		route.Get("/platform/scheduled-tasks/{name}", scheduledtasks.Show).Name("platform.scheduled-tasks.show")
		route.Get("/platform/ops", platformops.Index).Name("platform.ops.index")
	})

	route.Middleware(authz.Permission{Slug: "platform.tenants.manage"}).Group(func(route *routing.Router) {
		route.Post("/platform/ops/self-check", platformops.SelfCheck).Name("platform.ops.self-check")
		route.Post("/platform/ops/{action}", platformops.Run).Name("platform.ops.run")

		route.Get("/platform/entitlements", entitlements.Edit).Name("platform.entitlements.edit")
		route.Put("/platform/entitlements", entitlements.Update).Name("platform.entitlements.update")
		route.Get("/platform/plans", plans.Index).Name("platform.plans.index")
		route.Get("/platform/plans/create", plans.Create).Name("platform.plans.create")
		route.Post("/platform/plans", plans.Store).Name("platform.plans.store")
		route.Get("/platform/plans/{plan}/edit", plans.Edit).Name("platform.plans.edit")
		route.Put("/platform/plans/{plan}", plans.Update).Name("platform.plans.update")
		route.Delete("/platform/plans/{plan}", plans.Destroy).Name("platform.plans.destroy")
		route.Get("/platform/addons", addons.Index).Name("platform.addons.index")
		route.Get("/platform/addons/create", addons.Create).Name("platform.addons.create")
		route.Post("/platform/addons", addons.Store).Name("platform.addons.store")
		route.Get("/platform/addons/{addon}/edit", addons.Edit).Name("platform.addons.edit")
		route.Put("/platform/addons/{addon}", addons.Update).Name("platform.addons.update")
		route.Delete("/platform/addons/{addon}", addons.Destroy).Name("platform.addons.destroy")
		route.Get("/platform/tenants/create", tenants.Create).Name("platform.tenants.create")
		route.Post("/platform/tenants", tenants.Store).Name("platform.tenants.store")
		route.Put("/platform/tenants/{tenant}", tenants.Update).Name("platform.tenants.update")
		route.Post("/platform/tenants/{tenant}/domains/{domain}/verify", tenantdomains.Verify).Name("platform.tenants.domains.verify")
		route.Post("/platform/tenants/{tenant}/operations", tenantoperations.Store).Name("platform.tenants.operations.store")
		route.Get("/platform/tenants/{tenant}/backups/{backup}/download", tenantbackups.Download).Name("platform.tenants.backups.download")
		route.Post("/platform/tenant-migrations", tenantmigrationbatches.Store).Name("platform.tenant-migrations.store")
		route.Post("/platform/tenants/{tenant}/suspension", tenantsuspensions.Store).Name("platform.tenants.suspension.store")
		route.Delete("/platform/tenants/{tenant}/suspension", tenantsuspensions.Destroy).Name("platform.tenants.suspension.destroy")
		route.Post("/platform/tenants/{tenant}/probe", tenantprobes.Store).Name("platform.tenants.probe.store")
		route.Put("/platform/tenants/{tenant}/database", tenantdatabases.Update).Name("platform.tenants.database.update")
		route.Put("/platform/tenants/{tenant}/storage", tenantstorage.Update).Name("platform.tenants.storage.update")
		route.Delete("/platform/tenants/{tenant}/storage", tenantstorage.Destroy).Name("platform.tenants.storage.destroy")
		route.Post("/platform/tenants/{tenant}/storage/probe", tenantstorage.Probe).Name("platform.tenants.storage.probe")
		route.Post("/platform/operations/{operation}/retry", operationretries.Store).Name("platform.operations.retry.store")
		route.Post("/platform/scheduled-tasks/{name}/run", scheduledtasks.Run).Name("platform.scheduled-tasks.run")
		route.Put("/platform/tenants/{tenant}/plan", tenantplans.Update).Name("platform.tenants.plan.update")
		route.Post("/platform/tenants/{tenant}/impersonation", impersonation.Store).Name("platform.tenants.impersonation.store")
		route.Post("/platform/tenants/{tenant}/invites", invites.Store).Name("platform.tenants.invites.store")
		route.Delete("/platform/tenants/{tenant}/invites/{invite}", invites.Destroy).Name("platform.tenants.invites.destroy")
	})

	route.Middleware(authz.Permission{Slug: "platform.tenants.view"}).
		Get("/platform/tenants/{tenant}", tenants.Show).Name("platform.tenants.show")
}
