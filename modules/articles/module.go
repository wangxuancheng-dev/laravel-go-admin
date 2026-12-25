// Package articles is a sample business module: it owns its model, table,
// handlers, permissions and menu, and plugs into the tenant console.
package articles

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/routing"

	"app/authz"
	"app/internal/features"
	"app/internal/module"
	"app/internal/softdelete"
	"app/models"
)

// ManageAll lets a user change articles written by others; without it, the
// update and delete permissions cover only the user's own articles.
const ManageAll = "articles.manage"

// ManageCategories lets a user create, rename, order and delete categories.
const ManageCategories = "articles.categories"

// Feature is the plan entitlement that turns the module on for a tenant.
const Feature = "articles"

var Module = module.Module{
	Name:     "articles",
	Share:    shareProps,
	Features: []module.Feature{{Slug: Feature, Name: "Articles", Tiers: []string{"free", "pro", "enterprise"}}},
	APIScopes: []module.APIScope{
		{Name: "articles:read", Permissions: []string{"articles.view"}},
		{Name: "articles:write", Permissions: []string{"articles.view", "articles.create", "articles.update", "articles.delete", "articles.manage"}},
	},
	Tenant: module.Console{
		Permissions: []module.Permission{
			{Slug: "articles.view", Name: "View articles", Group: "Articles", Roles: []string{"editor"}},
			{Slug: "articles.create", Name: "Create articles", Group: "Articles", Roles: []string{"editor"}},
			{Slug: "articles.update", Name: "Update articles", Group: "Articles", Roles: []string{"editor"}},
			{Slug: "articles.delete", Name: "Delete articles", Group: "Articles"},
			{Slug: ManageAll, Name: "Manage everyone's articles", Group: "Articles"},
			{Slug: ManageCategories, Name: "Manage article categories", Group: "Articles"},
		},
		Menus: []module.MenuItem{
			{Title: "Articles", Href: "/articles", Icon: "FileText", Permission: "articles.view", Feature: Feature, Section: "Content", Order: 210},
		},
		Migrations: []db.Migration{
			{Name: "2026_12_01_200200_create_article_categories_table", Run: createArticleCategoriesTable},
			{Name: "2026_12_01_200201_create_articles_table", Run: createArticlesTable},
		},
		Routes:        routes,
		API:           apiRoutes,
		Public:        publicRoutes,
		Sitemap:       sitemap,
		WebhookEvents: []string{Created{}.WebhookEvent(), Updated{}.WebhookEvent(), Deleted{}.WebhookEvent()},
	},
	Demo: demo,
}

func routes(route *routing.Router) {
	route.Middleware(features.Require{Flag: Feature}).Group(func(route *routing.Router) {
		route.Middleware(authz.Permission{Slug: "articles.view"}).Group(func(route *routing.Router) {
			route.Get("/articles", Index).Name("articles.index")
			route.Get("/article-categories", CategoryIndex).Name("articles.categories.index")
		})
		route.Middleware(authz.Permission{Slug: ManageCategories}).Group(func(route *routing.Router) {
			route.Post("/article-categories", CategoryStore).Name("articles.categories.store")
			route.Put("/article-categories/order", CategoryOrderUpdate).Name("articles.categories.order")
			route.Put("/article-categories/{articleCategory}", CategoryUpdate).Name("articles.categories.update")
			route.Delete("/article-categories/{articleCategory}", CategoryDestroy).Name("articles.categories.destroy")
		})
		route.Middleware(authz.Permission{Slug: "articles.create"}).Group(func(route *routing.Router) {
			route.Get("/articles/create", Create).Name("articles.create")
			route.Post("/articles", Store).Name("articles.store")
		})
		route.Middleware(authz.Permission{Slug: "articles.update"}).Group(func(route *routing.Router) {
			route.Get("/articles/{article}/edit", Edit).Name("articles.edit")
			route.Put("/articles/{article}", Update).Name("articles.update")
			route.Post("/articles/bulk-publish", BulkPublish).Name("articles.bulk-publish")
			route.Post("/articles/bulk-categorize", BulkCategorize).Name("articles.bulk-categorize")
		})
		route.Middleware(authz.Permission{Slug: "articles.delete"}).Group(func(route *routing.Router) {
			route.Delete("/articles/{article}", Destroy).Name("articles.destroy")
			route.Post("/articles/bulk-destroy", BulkDestroy).Name("articles.bulk-destroy")
			route.Post("/articles/{article}/restore", Restore).Name("articles.restore")
			route.Delete("/articles/{article}/force", ForceDestroy).Name("articles.force-destroy")
		})
	})
}

func demo(ctx context.Context) error {
	exists, err := model.Query[Article]().Scope(softdelete.Alive[Article]).Exists(ctx)
	if err != nil || exists {
		return err
	}

	author, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).OrderBy("id").First(ctx)
	if err != nil {
		return err
	}

	body := "Welcome to Laravel Go Admin. This is a sample article."
	return model.Create(ctx, &Article{
		UserID:    author.ID,
		Title:     "Hello Laravel Go Admin",
		Slug:      "hello-laravel-go-admin",
		Body:      &body,
		Published: true,
	})
}

func apiRoutes(route *routing.Router) {
	route.Middleware(features.Require{Flag: Feature}).Group(func(route *routing.Router) {
		route.Middleware(authz.Permission{Slug: "articles.view"}).Group(func(route *routing.Router) {
			route.Get("/articles", APIIndex)
			route.Get("/articles/{article}", APIShow)
			route.Get("/article-categories", CategoryIndex)
		})
		route.Middleware(authz.Permission{Slug: "articles.create"}).
			Post("/articles", APIStore)
		route.Middleware(authz.Permission{Slug: "articles.update"}).
			Put("/articles/{article}", APIUpdate)
		route.Middleware(authz.Permission{Slug: "articles.delete"}).
			Delete("/articles/{article}", APIDestroy)
	})
}
