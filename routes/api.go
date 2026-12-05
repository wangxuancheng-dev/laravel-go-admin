package routes

import (
	"os"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/apitoken"
	"app/authz"
	"app/handlers/apiclients"
	"app/handlers/apitokens"
	"app/handlers/notifications"
	"app/handlers/openapi"
	"app/handlers/operationlogs"
	"app/handlers/passwords"
	"app/handlers/profile"
	"app/handlers/roles"
	"app/handlers/securitylogs"
	"app/handlers/usage"
	"app/handlers/users"
	"app/handlers/webhooks"
	"app/internal/features"
	"app/internal/metering"
	"app/internal/module"
	"app/internal/quota"
	"app/internal/tenancy"
	appmw "app/middleware"
)

func API(route *routing.Router, cfg *config.Config) {
	route.Get("/version", version)

	route.Prefix("/v1").Middleware(appmw.APIVersionHeaders{}).Group(func(route *routing.Router) {
		route.Get("/openapi.json", openapi.JSON)
		route.Post("/forgot-password", passwords.APISendResetLink)
		route.Post("/reset-password", passwords.APIResetPassword)

		route.Middleware(features.Require{Flag: "api"}).Group(func(route *routing.Router) {
			route.Post("/tokens", apitokens.Store)

			route.Middleware(auth.Via(apitoken.User), authz.LoadUser{}, appmw.RequireVerifiedAPI{}, quota.Middleware{}, metering.Middleware{}).Group(func(route *routing.Router) {
				apiV1Authenticated(route)
			})
		})
	})
}

func apiV1Authenticated(route *routing.Router) {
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
		route.Delete("/clients/{client}", apiclients.Destroy)
	})

	route.Middleware(authz.Permission{Slug: "webhooks.manage"}).Group(func(route *routing.Router) {
		route.Get("/webhooks", webhooks.Index)
		route.Post("/webhooks", webhooks.Store)
		route.Delete("/webhooks/{webhook}", webhooks.Destroy)
	})

	route.Middleware(authz.Permission{Slug: "logs.view"}).Group(func(route *routing.Router) {
		route.Get("/operation-logs", operationlogs.APIIndex)
		route.Get("/operation-logs/export", operationlogs.Export)
	})

	route.Middleware(authz.Permission{Slug: "security.view"}).Group(func(route *routing.Router) {
		route.Get("/security-logs", securitylogs.APIIndex)
		route.Get("/security-logs/export", securitylogs.Export)
	})

	route.Middleware(features.Require{Flag: "metering"}, authz.Permission{Slug: "usage.view"}).
		Get("/usage", usage.Show)

	for _, scope := range []module.Scope{module.Tenant, module.Platform} {
		route.Middleware(tenancy.RequireScope{Scope: scope}).Group(func(route *routing.Router) {
			module.MountAPI(route, scope)
		})
	}
}

func version(*web.Request) *web.Response {
	appVersion := strings.TrimSpace(readVersion())
	return web.JSON(map[string]string{
		"laravel": laravel.Version,
		"app":     appVersion,
	})
}

func readVersion() string {
	b, err := os.ReadFile("VERSION")
	if err != nil {
		return ""
	}
	return string(b)
}
