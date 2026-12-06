// Package media is the tenant media library: single-file and chunked uploads,
// and the "used by" record of every file. It is a foundation module; modules
// that embed its files register a Usable rather than being imported here.
package media

import (
	"go.laravel.com/db"
	"go.laravel.com/routing"

	"app/authz"
	"app/internal/module"
)

var Module = module.Module{
	Name: "media",
	Tenant: module.Console{
		Permissions: []module.Permission{
			{Slug: "media.view", Name: "View media", Group: "Media", Roles: []string{"editor"}},
			{Slug: "media.manage", Name: "Manage media", Group: "Media"},
		},
		Menus: []module.MenuItem{
			{Title: "Media", Href: "/media", Icon: "Image", Permission: "media.view", Section: "Content", Order: 230},
		},
		Migrations: []db.Migration{
			{Name: "2026_12_04_190000_create_media_files", Run: createMediaFilesTable},
			{Name: "2026_12_04_190100_create_media_usages", Run: createMediaUsagesTable},
			{Name: "2026_12_04_190200_create_media_variants", Run: createMediaVariantsTable},
		},
		Routes: routes,
		API:    apiRoutes,
	},
}

func routes(route *routing.Router) {
	route.Middleware(authz.Permission{Slug: "media.view"}).Group(func(route *routing.Router) {
		route.Get("/media", Index).Name("media.index")
		route.Get("/media/{mediaFile}/file", ShowFile).Name("media.file")
		route.Get("/media/{mediaFile}/thumb", ShowThumb).Name("media.thumb")
	})
	route.Middleware(authz.Permission{Slug: "media.manage"}).Group(func(route *routing.Router) {
		route.Post("/media", Store).Name("media.store")
		route.Post("/media/chunks", ChunkStore).Name("media.chunks.store")
		route.Delete("/media/{mediaFile}", Destroy).Name("media.destroy")
		route.Post("/media/{mediaFile}/restore", Restore).Name("media.restore")
		route.Delete("/media/{mediaFile}/force", ForceDestroy).Name("media.force-destroy")
	})
}

func apiRoutes(route *routing.Router) {
	route.Middleware(authz.Permission{Slug: "media.view"}).Group(func(route *routing.Router) {
		route.Get("/media", APIIndex)
		route.Get("/media/{mediaFile}/file", ShowFile)
		route.Get("/media/{mediaFile}/thumb", ShowThumb)
	})
	route.Middleware(authz.Permission{Slug: "media.manage"}).Group(func(route *routing.Router) {
		route.Post("/media", APIStore)
		route.Delete("/media/{mediaFile}", APIDestroy)
	})
}
