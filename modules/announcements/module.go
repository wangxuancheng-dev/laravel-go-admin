// Package announcements posts notices to a workspace's users, with read state
// and pinning. The platform console writes broadcasts for every tenant: the
// Broadcast job copies each into the tenants' own announcements.
package announcements

import (
	"go.laravel.com/db"
	"go.laravel.com/routing"

	"app/authz"
	"app/internal/module"
	"app/models"
)

var Module = module.Module{
	Name: "announcements",
	Jobs: []any{Broadcast{}},
	Tenant: module.Console{
		Permissions: []module.Permission{
			{Slug: "announcements.view", Name: "View announcements", Group: "Announcements", Roles: []string{"editor"}},
			{Slug: "announcements.create", Name: "Create announcements", Group: "Announcements"},
			{Slug: "announcements.update", Name: "Update announcements", Group: "Announcements"},
			{Slug: "announcements.delete", Name: "Delete announcements", Group: "Announcements"},
		},
		Menus: []module.MenuItem{
			{Title: "Announcements", Href: "/announcements", Icon: "Megaphone", Permission: "announcements.view", Section: "Content", Order: 225},
		},
		Migrations: []db.Migration{
			{Name: "2026_12_08_120000_create_announcements_table", Run: createAnnouncementsTable},
			{Name: "2026_12_08_120100_create_announcement_reads_table", Run: createAnnouncementReadsTable},
		},
		Routes:        routes,
		Notifications: []string{models.NotifyAnnouncementPublished},
	},
	Platform: module.Console{
		Permissions: []module.Permission{
			{Slug: "platform.announcements.view", Name: "View announcements", Group: "Announcements", Roles: []string{"viewer"}},
			{Slug: "platform.announcements.manage", Name: "Manage announcements", Group: "Announcements"},
		},
		Menus: []module.MenuItem{
			{Title: "Announcements", Href: "/platform/announcements", Icon: "Megaphone", Permission: "platform.announcements.view", Section: "Tenants", Order: 212},
		},
		Migrations: []db.Migration{
			{Name: "2026_12_08_120200_create_platform_announcements_table", Run: createPlatformAnnouncementsTable},
		},
		Routes: platformRoutes,
	},
}

func routes(route *routing.Router) {
	route.Middleware(authz.Permission{Slug: "announcements.view"}).Group(func(route *routing.Router) {
		route.Get("/announcements", Index).Name("announcements.index")
		route.Post("/announcements/read-all", ReadAllStore).Name("announcements.reads.all")
		route.Post("/announcements/{announcement}/read", ReadStore).Name("announcements.reads.store")
	})
	route.Middleware(authz.Permission{Slug: "announcements.create"}).Group(func(route *routing.Router) {
		route.Get("/announcements/create", Create).Name("announcements.create")
		route.Post("/announcements", Store).Name("announcements.store")
	})
	route.Middleware(authz.Permission{Slug: "announcements.update"}).Group(func(route *routing.Router) {
		route.Get("/announcements/{announcement}/edit", Edit).Name("announcements.edit")
		route.Put("/announcements/{announcement}", Update).Name("announcements.update")
		route.Post("/announcements/{announcement}/pin", PinStore).Name("announcements.pin.store")
		route.Delete("/announcements/{announcement}/pin", PinDestroy).Name("announcements.pin.destroy")
	})
	route.Middleware(authz.Permission{Slug: "announcements.delete"}).
		Delete("/announcements/{announcement}", Destroy).Name("announcements.destroy")
	// After /create and /{id}/edit so those static paths win.
	route.Middleware(authz.Permission{Slug: "announcements.view"}).
		Get("/announcements/{announcement}", Show).Name("announcements.show")
}

func platformRoutes(route *routing.Router) {
	route.Middleware(authz.Permission{Slug: "platform.announcements.view"}).
		Get("/platform/announcements", PlatformIndex).Name("platform.announcements.index")
	route.Middleware(authz.Permission{Slug: "platform.announcements.manage"}).Group(func(route *routing.Router) {
		route.Get("/platform/announcements/create", PlatformCreate).Name("platform.announcements.create")
		route.Post("/platform/announcements", PlatformStore).Name("platform.announcements.store")
		route.Get("/platform/announcements/{announcement}/edit", PlatformEdit).Name("platform.announcements.edit")
		route.Put("/platform/announcements/{announcement}", PlatformUpdate).Name("platform.announcements.update")
		route.Delete("/platform/announcements/{announcement}", PlatformDestroy).Name("platform.announcements.destroy")
		route.Post("/platform/announcements/{announcement}/pin", PlatformPinStore).Name("platform.announcements.pin.store")
		route.Delete("/platform/announcements/{announcement}/pin", PlatformPinDestroy).Name("platform.announcements.pin.destroy")
	})
}
