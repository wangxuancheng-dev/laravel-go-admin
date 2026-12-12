// Package media is the tenant media library: single-file and chunked uploads,
// and the "used by" record of every file. It is a foundation module; modules
// that embed its files register a Usable rather than being imported here.
package media

import (
	"go.laravel.com/db"
	"go.laravel.com/routing"

	"app/authz"
	"app/internal/features"
	"app/internal/module"
	"app/internal/quota"
	"app/internal/tenancy"
)

var Module = module.Module{
	Name:     "media",
	Features: []module.Feature{{Slug: features.MediaProtect, Name: "Media protection", Tiers: []string{"pro", "enterprise"}}},
	Limits: []module.Limit{
		{Slug: quota.StorageMB, Name: "Media storage", Unit: "MB", Tiers: map[string]int{"free": 1024, "pro": 20480}},
	},
	APIScopes: []module.APIScope{
		{Name: "media:read", Permissions: []string{"media.view"}},
		{Name: "media:write", Permissions: []string{"media.view", "media.manage"}},
	},
	Jobs:     []any{MakeSizes{}},
	Schedule: scheduledTasks(),
	Tenant: module.Console{
		Permissions: []module.Permission{
			{Slug: "media.view", Name: "View media", Group: "Media", Roles: []string{"editor"}},
			{Slug: "media.manage", Name: "Manage media", Group: "Media"},
		},
		Menus: []module.MenuItem{
			{Title: "Media", Href: "/media", Icon: "Image", Permission: "media.view", Section: "Content", Order: 230},
		},
		Migrations: []db.Migration{
			{Name: "2026_12_01_200100_create_media_folders_table", Run: createMediaFoldersTable},
			{Name: "2026_12_01_200101_create_media_files_table", Run: createMediaFilesTable},
			{Name: "2026_12_01_200102_create_media_usages_table", Run: createMediaUsagesTable},
			{Name: "2026_12_01_200103_create_media_variants_table", Run: createMediaVariantsTable},
			{Name: "2026_12_01_200104_create_media_shares_table", Run: createMediaSharesTable},
		},
		Routes: routes,
		API:    apiRoutes,
		Public: publicRoutes,
	},
}

func publicRoutes(route *routing.Router) {
	route.Middleware(tenancy.ThrottlePerMinute(60, "media-shared")).
		Get("/shared/media/{token}", ShowShared).Name("public.media.shared")
}

func routes(route *routing.Router) {
	route.Middleware(authz.Permission{Slug: "media.view"}).Group(func(route *routing.Router) {
		route.Get("/media", Index).Name("media.index")
		route.Get("/media/{mediaFile}/file", ShowFile).Name("media.file")
		route.Get("/media/{mediaFile}/thumb", ShowThumb).Name("media.thumb")
		route.Get("/media/{mediaFile}/medium", ShowMedium).Name("media.medium")
		route.Get("/media-folders", FolderIndex).Name("media.folders.index")
	})
	route.Middleware(authz.Permission{Slug: "media.manage"}).Group(func(route *routing.Router) {
		route.Post("/media", Store).Name("media.store")
		route.Post("/media/chunks", ChunkStore).Name("media.chunks.store")
		route.Post("/media/bulk-update", BulkUpdate).Name("media.bulk-update")
		route.Post("/media/bulk-destroy", BulkDestroy).Name("media.bulk-destroy")
		route.Post("/media/bulk-restore", BulkRestore).Name("media.bulk-restore")
		route.Post("/media/bulk-force-destroy", BulkForceDestroy).Name("media.bulk-force-destroy")
		route.Post("/media-folders", FolderStore).Name("media.folders.store")
		route.Put("/media-folders/{mediaFolder}", FolderUpdate).Name("media.folders.update")
		route.Delete("/media-folders/{mediaFolder}", FolderDestroy).Name("media.folders.destroy")
		route.Get("/media/{mediaFile}/shares", ShareIndex).Name("media.shares.index")
		route.Post("/media/{mediaFile}/shares", ShareStore).Name("media.shares.store")
		route.Delete("/media-shares/{mediaShare}", ShareDestroy).Name("media.shares.destroy")
		route.Put("/media/{mediaFile}", Update).Name("media.update")
		route.Post("/media/{mediaFile}/replacement", ReplacementStore).Name("media.replacement.store")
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
		route.Get("/media/{mediaFile}/medium", ShowMedium)
		route.Get("/media-folders", FolderIndex)
	})
	route.Middleware(authz.Permission{Slug: "media.manage"}).Group(func(route *routing.Router) {
		route.Post("/media", APIStore)
		route.Put("/media/{mediaFile}", APIUpdate)
		route.Post("/media/{mediaFile}/replacement", APIReplacementStore)
		route.Delete("/media/{mediaFile}", APIDestroy)
	})
}
