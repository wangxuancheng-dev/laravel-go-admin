package routes

import (
	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/apitoken"
	"app/authz"
	"app/handlers/apiclients"
	"app/handlers/apitokens"
	"app/handlers/operationlogs"
	"app/handlers/passwords"
	"app/handlers/profile"
	"app/handlers/roles"
	"app/handlers/usage"
	"app/handlers/users"
	"app/internal/metering"
	"app/internal/module"
	"app/internal/tenancy"
	"app/modules/articles"
)

func API(route *routing.Router, cfg *config.Config) {
	route.Get("/version", version)

	route.Prefix("/v1").Group(func(route *routing.Router) {
		route.Post("/tokens", apitokens.Store)
		route.Post("/forgot-password", passwords.APISendResetLink)
		route.Post("/reset-password", passwords.APIResetPassword)

		route.Middleware(auth.Via(apitoken.User), authz.LoadUser{}, metering.Middleware{}).Group(func(route *routing.Router) {
			route.Get("/me", profile.Me)

			route.Get("/tokens", apitokens.Index)
			route.Delete("/tokens/current", apitokens.Destroy)
			route.Delete("/tokens/{token}", apitokens.DestroyOne)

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
				route.Delete("/clients/{client}", apiclients.Destroy)
			})

			route.Middleware(authz.Permission{Slug: "logs.view"}).
				Get("/operation-logs", operationlogs.APIIndex)

			route.Middleware(authz.Permission{Slug: "usage.view"}).
				Get("/usage", usage.Show)

			route.Middleware(tenancy.RequireScope{Scope: module.Tenant}).Group(func(route *routing.Router) {
				route.Middleware(authz.Permission{Slug: "articles.view"}).Group(func(route *routing.Router) {
					route.Get("/articles", articles.APIIndex)
					route.Get("/articles/{article}", articles.APIShow)
				})
				route.Middleware(authz.Permission{Slug: "articles.create"}).
					Post("/articles", articles.APIStore)
				route.Middleware(authz.Permission{Slug: "articles.update"}).
					Put("/articles/{article}", articles.APIUpdate)
				route.Middleware(authz.Permission{Slug: "articles.delete"}).
					Delete("/articles/{article}", articles.APIDestroy)
			})
		})
	})
}

func version(*web.Request) *web.Response {
	return web.JSON(map[string]string{"laravel": laravel.Version})
}
