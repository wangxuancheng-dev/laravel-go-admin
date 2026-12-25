// Package core registers the built-in pages and /api/v1 routes: the tenant
// dashboard, and users, roles and operation logs in both consoles. Their
// handlers live under handlers/.
package core

import (
	"context"

	"go.laravel.com/model"
	"go.laravel.com/routing"

	"app/authz"
	"app/events"
	"app/handlers/apiclients"
	"app/handlers/apitokens"
	"app/handlers/backups"
	"app/handlers/dashboard"
	"app/handlers/departments"
	"app/handlers/domains"
	"app/handlers/exports"
	"app/handlers/failedjobs"
	"app/handlers/imports"
	"app/handlers/loginsecurity"
	"app/handlers/notifications"
	"app/handlers/operationlogs"
	"app/handlers/preferences"
	"app/handlers/profile"
	"app/handlers/profilesessions"
	"app/handlers/roleforcedestroys"
	"app/handlers/rolerestores"
	"app/handlers/roles"
	"app/handlers/securitylogs"
	"app/handlers/twofactor"
	"app/handlers/usage"
	"app/handlers/userdisables"
	"app/handlers/userforcedestroys"
	"app/handlers/userpasswordresets"
	"app/handlers/userrestores"
	"app/handlers/users"
	"app/handlers/usersessionrevokes"
	"app/handlers/usersessions"
	"app/handlers/usertwofactorclears"
	"app/handlers/webauthn"
	"app/handlers/webhooks"
	"app/internal/features"
	"app/internal/logretention"
	"app/internal/module"
	"app/internal/quota"
	"app/internal/softdelete"
	"app/internal/tenancy"
	"app/models"
)

var accountPermissions = []module.Permission{
	{Slug: "users.view", Name: "View users", Group: "Users"},
	{Slug: "users.manage", Name: "Manage users", Group: "Users"},
	{Slug: "roles.view", Name: "View roles", Group: "Roles"},
	{Slug: "roles.manage", Name: "Manage roles", Group: "Roles"},
	{Slug: "logs.view", Name: "View operation logs", Group: "System"},
	{Slug: "logs.manage", Name: "Manage failed jobs", Group: "System"},
	{Slug: "security.view", Name: "View security logs", Group: "System"},
	{Slug: "security.manage", Name: "Manage login security", Group: "System"},
	{Slug: "imports.manage", Name: "Import CSV data", Group: "System"},
	{Slug: "api.manage", Name: "Manage API tokens and clients", Group: "API"},
	{Slug: "usage.view", Name: "View usage", Group: "API"},
	{Slug: "webhooks.manage", Name: "Manage webhooks", Group: "API"},
}

var paid = []string{"pro", "enterprise"}

var Module = module.Module{
	Name: "core",
	Features: []module.Feature{
		{Slug: features.API, Name: "API", Tiers: []string{"free", "pro", "enterprise"}},
		{Slug: features.Webhooks, Name: "Webhooks", Tiers: paid},
		{Slug: features.Backups, Name: "Backups", Tiers: paid, Available: dailyBackups},
		// Always available: a workspace can sign in through its own login app
		// (a plugin's module.LoginProvider) as well as the platform's.
		{Slug: features.SSO, Name: "Single sign-on", Tiers: []string{"enterprise"}},
		{Slug: features.IPAllowlist, Name: "IP allowlist", Tiers: []string{"enterprise"}},
		{Slug: features.CustomDomains, Name: "Custom domains", Tiers: paid},
	},
	Limits: []module.Limit{
		{Slug: quota.Users, Name: "Users", Tiers: map[string]int{"free": 3, "pro": 20}, Used: countUsers},
		{Slug: quota.APIPerMinute, Name: "API per minute, per token", Tiers: map[string]int{"free": 60, "pro": 120, "enterprise": 600}},
		{Slug: quota.APIPerDay, Name: "API per day", Tiers: map[string]int{"free": 50_000, "pro": 500_000}},
		{Slug: quota.BackupsKept, Name: "Backups kept", Tiers: map[string]int{"free": 3, "pro": 14, "enterprise": 30}},
		{Slug: quota.LogDays, Name: "Log retention", Unit: "days", Min: logretention.MinSecurityDays, Tiers: map[string]int{"free": 30, "pro": 180}},
		{Slug: quota.CustomDomains, Name: "Custom domains", Tiers: map[string]int{"free": 0, "pro": 3, "enterprise": 10}, Used: countCustomDomains},
	},
	APIScopes: []module.APIScope{
		{Name: "users:read", Permissions: []string{"users.view"}},
		{Name: "users:write", Permissions: []string{"users.view", "users.manage"}},
		{Name: "roles:read", Permissions: []string{"roles.view"}},
		{Name: "logs:read", Permissions: []string{"logs.view"}},
		{Name: "security:read", Permissions: []string{"security.view"}},
		{Name: "usage:read", Permissions: []string{"usage.view"}},
		{Name: "webhooks:manage", Permissions: []string{"webhooks.manage"}},
	},
	Tenant: module.Console{
		Roles: []module.Role{{Slug: "editor", Name: "Editor", Description: "Manage content"}},
		Permissions: append([]module.Permission{
			{Slug: "dashboard.view", Name: "View dashboard", Group: "Dashboard", Roles: []string{"editor"}},
			{Slug: "backups.download", Name: "Download backups", Group: "System"},
			{Slug: "domains.manage", Name: "Manage custom domains", Group: "System"},
			{Slug: "departments.view", Name: "View departments", Group: "Departments"},
			{Slug: "departments.manage", Name: "Manage departments", Group: "Departments"},
		}, accountPermissions...),
		Menus: append([]module.MenuItem{
			{Title: "Dashboard", Href: "/dashboard", Icon: "LayoutDashboard", Permission: "dashboard.view", Order: 100},
		}, append(accountMenus(), []module.MenuItem{
			{Title: "Departments", Href: "/departments", Icon: "Network", Permission: "departments.view", Section: "Access", Order: 415},
			{Title: "Webhooks", Href: "/webhooks", Icon: "Webhook", Permission: "webhooks.manage", Feature: features.Webhooks, Group: "API", Order: 540},
			{Title: "Custom domains", Href: "/domains", Icon: "Globe", Permission: "domains.manage", Feature: features.CustomDomains, Section: "Configuration", Order: 330},
			{Title: "Backups", Href: "/backups", Icon: "DatabaseBackup", Permission: "backups.download", Feature: features.Backups, Group: "System", Order: 655},
			{Title: "Exports", Href: "/exports", Icon: "Download", Permission: "logs.view", Group: "System", Order: 640},
			{Title: "Failed jobs", Href: "/failed-jobs", Icon: "TriangleAlert", Permission: "logs.view", Group: "System", Order: 645},
			{Title: "Imports", Href: "/imports", Icon: "Upload", Permission: "imports.manage", Group: "System", Order: 650},
			{Title: "Notifications", Href: "/notifications", Icon: "Bell", Account: true, Order: 910},
			{Title: "Profile", Href: "/profile", Icon: "UserRound", Account: true, Order: 920},
		}...)...),
		Routes: func(route *routing.Router) {
			route.Middleware(authz.Permission{Slug: "dashboard.view"}).
				Get("/dashboard", dashboard.Show).Name("dashboard")
			accountRoutes(route, "")
			departmentRoutes(route)
			profileRoutes(route, "")
			webhookRoutes(route)
			route.Middleware(features.Require{Flag: features.Backups}, authz.Permission{Slug: "backups.download"}).Group(func(route *routing.Router) {
				route.Get("/backups", backups.Index).Name("backups.index")
				route.Get("/backups/{backup}/download", backups.Download).Name("backups.download")
			})
			route.Middleware(features.Require{Flag: features.CustomDomains}, authz.Permission{Slug: "domains.manage"}).Group(func(route *routing.Router) {
				route.Get("/domains", domains.Index).Name("domains.index")
				route.Post("/domains", domains.Store).Name("domains.store")
				route.Post("/domains/{domain}/verify", domains.Verify).Name("domains.verify")
				route.Post("/domains/{domain}/primary", domains.SetPrimary).Name("domains.primary")
				route.Put("/domains/{domain}", domains.Update).Name("domains.update")
				route.Delete("/domains/{domain}", domains.Destroy).Name("domains.destroy")
			})
		},
		API:           webhookAPIRoutes,
		WebhookEvents: []string{events.UserCreated{}.WebhookEvent()},
		Notifications: notificationEvents,
		GroupAlerts:   []string{models.NotifyPlanEnding},
	},
	Platform: module.Console{
		Roles:       []module.Role{{Slug: "viewer", Name: "Viewer", Description: "Read-only platform access"}},
		Permissions: accountPermissions,
		Menus: append(accountMenus(), []module.MenuItem{
			{Title: "Exports", Href: "/exports", Icon: "Download", Permission: "logs.view", Group: "System", Order: 640},
			{Title: "Failed jobs", Href: "/failed-jobs", Icon: "TriangleAlert", Permission: "logs.view", Group: "System", Order: 645},
			{Title: "Imports", Href: "/imports", Icon: "Upload", Permission: "imports.manage", Group: "System", Order: 650},
			{Title: "Notifications", Href: "/notifications", Icon: "Bell", Account: true, Order: 910},
			{Title: "Profile", Href: "/profile", Icon: "UserRound", Account: true, Order: 920},
		}...),
		Routes: func(route *routing.Router) {
			accountRoutes(route, "platform.")
			profileRoutes(route, "platform.")
		},
		Notifications: notificationEvents,
		GroupAlerts:   []string{models.NotifyPlanEnding},
	},
	SharedAPI: accountAPIRoutes,
}

var notificationEvents = []string{
	models.NotifyUserCreated, models.NotifyExportReady, models.NotifyWebhookFailed,
	models.NotifySecurity, models.NotifyPlanEnding,
}

func countUsers(ctx context.Context) (int64, error) {
	n, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).Count(ctx)
	return int64(n), err
}

func countCustomDomains(ctx context.Context) (int64, error) {
	tenant := tenancy.From(ctx).Tenant
	if !tenancy.Enabled(ctx) || tenant == nil {
		return 0, nil
	}
	n, err := model.Query[models.TenantDomain]().Where("tenant_id", "=", tenant.ID).Count(tenancy.Platform(ctx))
	return int64(n), err
}

// dailyBackups: without them a tenant would have nothing to download.
func dailyBackups(ctx context.Context) bool {
	return tenancy.ConfigFrom(ctx).BackupDaily
}

func accountMenus() []module.MenuItem {
	return []module.MenuItem{
		{Title: "Users", Href: "/users", Icon: "Users", Permission: "users.view", Section: "Access", Order: 410},
		{Title: "Roles", Href: "/roles", Icon: "Shield", Permission: "roles.view", Section: "Access", Order: 420},
		{Title: "API tokens", Href: "/api-tokens", Icon: "KeyRound", Permission: "api.manage", Feature: features.API, Group: "API", Order: 510},
		{Title: "API clients", Href: "/api-clients", Icon: "Cable", Permission: "api.manage", Feature: features.API, Group: "API", Order: 520},
		{Title: "Usage", Href: "/usage", Icon: "ChartColumn", Permission: "usage.view", Feature: features.API, Group: "API", Order: 530},
		{Title: "Login security", Href: "/login-security", Icon: "ShieldCheck", Permission: "security.manage", Group: "System", Order: 610},
		{Title: "Security logs", Href: "/security-logs", Icon: "ShieldAlert", Permission: "security.view", Group: "System", Order: 620},
		{Title: "Operation logs", Href: "/operation-logs", Icon: "ScrollText", Permission: "logs.view", Group: "System", Order: 630},
	}
}

// accountRoutes registers the same handlers in each console, under its route
// name prefix; they redirect with tenancy.Path.
func accountRoutes(route *routing.Router, name string) {
	route.Middleware(authz.Permission{Slug: "users.view"}).
		Get("/users", users.Index).Name(name + "users.index")
	route.Middleware(authz.Permission{Slug: "users.manage"}).Group(func(route *routing.Router) {
		route.Get("/users/create", users.Create).Name(name + "users.create")
		route.Post("/users", users.Store).Name(name + "users.store")
		route.Get("/users/{user}/edit", users.Edit).Name(name + "users.edit")
		route.Put("/users/{user}", users.Update).Name(name + "users.update")
		route.Delete("/users/{user}", users.Destroy).Name(name + "users.destroy")
		route.Post("/users/{user}/restore", userrestores.Store).Name(name + "users.restore")
		route.Delete("/users/{user}/force", userforcedestroys.Destroy).Name(name + "users.force-destroy")
		route.Post("/users/{user}/password-reset", userpasswordresets.Store).Name(name + "users.password-reset")
		route.Delete("/users/{user}/two-factor", usertwofactorclears.Destroy).Name(name + "users.two-factor.destroy")
		route.Post("/users/{user}/sessions/revoke", usersessionrevokes.Store).Name(name + "users.sessions.revoke")
		route.Delete("/users/{user}/sessions/{session}", usersessions.Destroy).Name(name + "users.sessions.destroy")
		route.Post("/users/{user}/disable", userdisables.Store).Name(name + "users.disable")
		route.Delete("/users/{user}/disable", userdisables.Destroy).Name(name + "users.enable")
	})

	route.Middleware(authz.Permission{Slug: "roles.view"}).
		Get("/roles", roles.Index).Name(name + "roles.index")
	route.Middleware(authz.Permission{Slug: "roles.manage"}).Group(func(route *routing.Router) {
		route.Get("/roles/create", roles.Create).Name(name + "roles.create")
		route.Post("/roles", roles.Store).Name(name + "roles.store")
		route.Get("/roles/{role}/edit", roles.Edit).Name(name + "roles.edit")
		route.Put("/roles/{role}", roles.Update).Name(name + "roles.update")
		route.Delete("/roles/{role}", roles.Destroy).Name(name + "roles.destroy")
		route.Post("/roles/{role}/restore", rolerestores.Store).Name(name + "roles.restore")
		route.Delete("/roles/{role}/force", roleforcedestroys.Destroy).Name(name + "roles.force-destroy")
	})

	route.Middleware(features.Require{Flag: features.API}, authz.Permission{Slug: "api.manage"}).Group(func(route *routing.Router) {
		route.Get("/api-tokens", apitokens.Index).Name(name + "api-tokens.index")
		route.Post("/api-tokens", apitokens.StoreForSession).Name(name + "api-tokens.store")
		route.Delete("/api-tokens/{token}", apitokens.DestroyOne).Name(name + "api-tokens.destroy")
		route.Get("/api-clients", apiclients.Index).Name(name + "api-clients.index")
		route.Post("/api-clients", apiclients.Store).Name(name + "api-clients.store")
		route.Post("/api-clients/{client}/rotate", apiclients.Rotate).Name(name + "api-clients.rotate")
		route.Put("/api-clients/{client}", apiclients.Update).Name(name + "api-clients.update")
		route.Delete("/api-clients/{client}", apiclients.Destroy).Name(name + "api-clients.destroy")
	})

	route.Middleware(features.Require{Flag: features.API}, authz.Permission{Slug: "usage.view"}).
		Get("/usage", usage.Show).Name(name + "usage.show")

	route.Middleware(authz.Permission{Slug: "logs.view"}).Group(func(route *routing.Router) {
		route.Get("/operation-logs", operationlogs.Index).Name(name + "logs.index")
		route.Get("/operation-logs/export", operationlogs.Export).Name(name + "logs.export")
		route.Post("/operation-logs/exports", exports.StoreOperationLogs).Name(name + "logs.exports.store")
		route.Get("/exports", exports.Index).Name(name + "exports.index")
		route.Get("/exports/{export}/download", exports.Download).Name(name + "exports.download")
		route.Get("/failed-jobs", failedjobs.Index).Name(name + "failed-jobs.index")
	})
	route.Middleware(authz.Permission{Slug: "logs.manage"}).Group(func(route *routing.Router) {
		route.Post("/failed-jobs/{job}/retry", failedjobs.Retry).Name(name + "failed-jobs.retry")
		route.Delete("/failed-jobs/{job}", failedjobs.Destroy).Name(name + "failed-jobs.destroy")
	})

	route.Middleware(authz.Permission{Slug: "security.view"}).Group(func(route *routing.Router) {
		route.Get("/security-logs", securitylogs.Index).Name(name + "security-logs.index")
		route.Get("/security-logs/export", securitylogs.Export).Name(name + "security-logs.export")
		route.Post("/security-logs/exports", exports.StoreSecurityLogs).Name(name + "security-logs.exports.store")
	})

	route.Middleware(authz.Permission{Slug: "security.manage"}).Group(func(route *routing.Router) {
		route.Get("/login-security", loginsecurity.Edit).Name(name + "login-security.edit")
		route.Put("/login-security", loginsecurity.UpdatePolicy).Name(name + "login-security.update")
		route.Post("/login-security/allowlist", loginsecurity.StoreAllow).Name(name + "login-security.allowlist.store")
		route.Delete("/login-security/allowlist/{entry}", loginsecurity.DestroyAllow).Name(name + "login-security.allowlist.destroy")
	})

	route.Middleware(authz.Permission{Slug: "imports.manage"}).Group(func(route *routing.Router) {
		route.Get("/imports", imports.Index).Name(name + "imports.index")
		route.Post("/imports/users", imports.StoreUsers).Name(name + "imports.users.store")
		route.Get("/imports/{importJob}/download", imports.Download).Name(name + "imports.download")
	})
}

// departmentRoutes exist in the tenant console only: platform operators
// aren't organized into departments.
func departmentRoutes(route *routing.Router) {
	route.Middleware(authz.Permission{Slug: "departments.view"}).
		Get("/departments", departments.Index).Name("departments.index")
	route.Middleware(authz.Permission{Slug: "departments.manage"}).Group(func(route *routing.Router) {
		route.Post("/departments", departments.Store).Name("departments.store")
		route.Put("/departments/{department}", departments.Update).Name("departments.update")
		route.Delete("/departments/{department}", departments.Destroy).Name("departments.destroy")
	})
}

func profileRoutes(route *routing.Router, name string) {
	route.Get("/profile", profile.Edit).Name(name + "profile.edit")
	route.Post("/profile", profile.Update).Name(name + "profile.update")
	route.Post("/profile/sessions/logout-others", profile.DestroyOtherSessions).Name(name + "profile.sessions.destroy-others")
	route.Delete("/profile/sessions/{session}", profilesessions.Destroy).Name(name + "profile.sessions.destroy")
	route.Get("/profile/two-factor", twofactor.Setup).Name(name + "profile.two-factor.setup")
	route.Post("/profile/two-factor", twofactor.Confirm).Name(name + "profile.two-factor.confirm")
	route.Delete("/profile/two-factor", twofactor.Disable).Name(name + "profile.two-factor.destroy")
	route.Post("/profile/passkeys/options", webauthn.RegisterOptions).Name(name + "profile.passkeys.options")
	route.Post("/profile/passkeys", webauthn.RegisterFinish).Name(name + "profile.passkeys.store")
	route.Delete("/profile/passkeys/{credential}", webauthn.Destroy).Name(name + "profile.passkeys.destroy")
	route.Put("/profile/preferences", preferences.Update).Name(name + "profile.preferences.update")
	route.Get("/notifications", notifications.Index).Name(name + "notifications.index")
	route.Get("/notifications/stream", notifications.Stream).Name(name + "notifications.stream")
	route.Get("/notifications/preferences", notifications.Preferences).Name(name + "notifications.preferences")
	route.Put("/notifications/preferences", notifications.UpdatePreferences).Name(name + "notifications.preferences.update")
	route.Post("/notifications/{notification}/read", notifications.Update).Name(name + "notifications.read")
	route.Post("/notifications/read-all", notifications.MarkAll).Name(name + "notifications.read-all")
}

func webhookRoutes(route *routing.Router) {
	route.Middleware(features.Require{Flag: features.Webhooks}, authz.Permission{Slug: "webhooks.manage"}).Group(func(route *routing.Router) {
		route.Get("/webhooks", webhooks.Index).Name("webhooks.index")
		route.Post("/webhooks", webhooks.Store).Name("webhooks.store")
		route.Post("/webhooks/{webhook}/rotate-secret", webhooks.RotateSecret).Name("webhooks.rotate-secret")
		route.Delete("/webhooks/{webhook}", webhooks.Destroy).Name("webhooks.destroy")
		route.Post("/webhooks/{webhook}/test", webhooks.SendTest).Name("webhooks.test")
		route.Post("/webhooks/deliveries/{delivery}/retry", webhooks.RetryDelivery).Name("webhooks.deliveries.retry")
	})
}

// accountAPIRoutes serves the caller's own account and the console's people,
// logs and API clients; the token's host decides which console's data it sees.
func accountAPIRoutes(route *routing.Router) {
	route.Get("/me", profile.Me)

	route.Get("/tokens", apitokens.Index)
	route.Delete("/tokens/current", apitokens.Destroy)
	route.Delete("/tokens/{token}", apitokens.DestroyOne)

	route.Get("/notifications", notifications.Index)
	route.Post("/notifications/{notification}/read", notifications.Update)
	route.Post("/notifications/read-all", notifications.MarkAll)

	route.Middleware(authz.Permission{Slug: "users.view"}).Group(func(route *routing.Router) {
		route.Get("/users", users.APIIndex)
		route.Get("/users/{user}", users.APIShow)
	})

	route.Middleware(authz.Permission{Slug: "roles.view"}).Group(func(route *routing.Router) {
		route.Get("/roles", roles.APIIndex)
		route.Get("/roles/{role}", roles.APIShow)
	})

	route.Middleware(authz.Permission{Slug: "api.manage"}).Group(func(route *routing.Router) {
		route.Get("/clients", apiclients.Index)
		route.Post("/clients", apiclients.Store)
		route.Put("/clients/{client}", apiclients.Update)
		route.Delete("/clients/{client}", apiclients.Destroy)
	})

	route.Middleware(authz.Permission{Slug: "logs.view"}).Group(func(route *routing.Router) {
		route.Get("/operation-logs", operationlogs.APIIndex)
		route.Get("/operation-logs/export", operationlogs.Export)
	})

	route.Middleware(authz.Permission{Slug: "security.view"}).Group(func(route *routing.Router) {
		route.Get("/security-logs", securitylogs.APIIndex)
		route.Get("/security-logs/export", securitylogs.Export)
	})

	route.Middleware(authz.Permission{Slug: "usage.view"}).
		Get("/usage", usage.Show)
}

func webhookAPIRoutes(route *routing.Router) {
	route.Middleware(features.Require{Flag: features.Webhooks}, authz.Permission{Slug: "webhooks.manage"}).Group(func(route *routing.Router) {
		route.Get("/webhooks", webhooks.Index)
		route.Post("/webhooks", webhooks.Store)
		route.Delete("/webhooks/{webhook}", webhooks.Destroy)
	})
}
