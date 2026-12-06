package dictionaries

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/routing"

	"app/authz"
	"app/internal/features"
	"app/internal/module"
	"app/internal/softdelete"
)

// Feature is the plan entitlement that turns the module on for a tenant.
const Feature = "dictionaries"

var Module = module.Module{
	Name:      "dictionaries",
	Features:  []module.Feature{{Slug: Feature, Name: "Dictionaries", Plans: []string{"free", "pro", "enterprise"}}},
	APIScopes: []module.APIScope{{Name: "dictionaries:read", Permissions: []string{"dictionaries.view"}}},
	Tenant: module.Console{
		Permissions: []module.Permission{
			{Slug: "dictionaries.view", Name: "View dictionaries", Group: "Dictionaries", Roles: []string{"editor"}},
			{Slug: "dictionaries.manage", Name: "Manage dictionaries", Group: "Dictionaries"},
		},
		Menus: []module.MenuItem{
			{Title: "Dictionaries", Href: "/dictionaries", Icon: "BookMarked", Permission: "dictionaries.view", Feature: Feature, Section: "Configuration", Order: 310},
		},
		Migrations: []db.Migration{
			{Name: "2026_12_04_210000_create_dictionaries_table", Run: createDictionariesTable},
			{Name: "2026_12_04_210001_create_dictionary_items_table", Run: createDictionaryItemsTable},
		},
		Routes: routes,
		API:    apiRoutes,
	},
	Demo: demo,
}

func routes(route *routing.Router) {
	route.Middleware(features.Require{Flag: Feature}).Group(webRoutes)
}

func webRoutes(route *routing.Router) {
	route.Middleware(authz.Permission{Slug: "dictionaries.manage"}).Group(func(route *routing.Router) {
		route.Get("/dictionaries/create", Create).Name("dictionaries.create")
		route.Post("/dictionaries", Store).Name("dictionaries.store")
	})
	route.Middleware(authz.Permission{Slug: "dictionaries.view"}).Group(func(route *routing.Router) {
		route.Get("/dictionaries", Index).Name("dictionaries.index")
		route.Get("/dictionaries/{dictionary}", Show).Name("dictionaries.show")
	})
	route.Middleware(authz.Permission{Slug: "dictionaries.manage"}).Group(func(route *routing.Router) {
		route.Get("/dictionaries/{dictionary}/edit", Edit).Name("dictionaries.edit")
		route.Put("/dictionaries/{dictionary}", Update).Name("dictionaries.update")
		route.Delete("/dictionaries/{dictionary}", Destroy).Name("dictionaries.destroy")
		route.Post("/dictionaries/{dictionary}/restore", Restore).Name("dictionaries.restore")
		route.Delete("/dictionaries/{dictionary}/force", ForceDestroy).Name("dictionaries.force-destroy")
		route.Post("/dictionaries/{dictionary}/items", StoreItem).Name("dictionaries.items.store")
		route.Put("/dictionaries/{dictionary}/items/{item}", UpdateItem).Name("dictionaries.items.update")
		route.Delete("/dictionaries/{dictionary}/items/{item}", DestroyItem).Name("dictionaries.items.destroy")
		route.Post("/dictionaries/{dictionary}/items/{item}/restore", RestoreItem).Name("dictionaries.items.restore")
		route.Delete("/dictionaries/{dictionary}/items/{item}/force", ForceDestroyItem).Name("dictionaries.items.force-destroy")
	})
}

func demo(ctx context.Context) error {
	exists, err := model.Query[Dictionary]().Scope(softdelete.Alive[Dictionary]).Where("code", "=", "user_status").Exists(ctx)
	if err != nil || exists {
		return err
	}
	dict := Dictionary{Code: "user_status", Name: "User status"}
	if err := model.Create(ctx, &dict); err != nil {
		return err
	}
	return model.Create(ctx, &DictionaryItem{
		DictionaryID: dict.ID, Label: "Active", Value: "active", Sort: 1, Enabled: true,
	})
}

func apiRoutes(route *routing.Router) {
	route.Middleware(features.Require{Flag: Feature}, authz.Permission{Slug: "dictionaries.view"}).
		Get("/dictionaries/{code}", APIByCode)
}
