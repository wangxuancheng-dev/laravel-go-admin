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
	"app/handlers/apitokens"
	"app/handlers/openapi"
	"app/handlers/passwords"
	"app/internal/features"
	"app/internal/metering"
	"app/internal/module"
	"app/internal/quota"
	"app/internal/tenancy"
	appmw "app/middleware"
	"app/models"
)

// PublicPerMinute is how many requests one visitor IP may make to a tenant's
// public pages, and separately to its public API, each minute.
const PublicPerMinute = 120

func API(route *routing.Router, cfg *config.Config) {
	route.Get("/version", version)

	// Visitors' API: no token, no plan quota, outside the IP allowlist.
	route.Prefix("/public/v1").
		Middleware(appmw.APIVersionHeaders{}, tenancy.RequireScope{Scope: module.Tenant}, tenancy.RequirePurpose{Purpose: models.DomainPublic}, tenancy.ThrottlePerMinute(PublicPerMinute, "public-api")).
		Group(func(route *routing.Router) {
			route.Get("/openapi.json", openapi.PublicJSON)
			module.MountPublicAPI(route)
		})

	route.Prefix("/v1").Middleware(appmw.APIVersionHeaders{}, tenancy.RequirePurpose{Purpose: models.DomainConsole}, appmw.IPAllowlist{}).Group(func(route *routing.Router) {
		route.Get("/openapi.json", openapi.JSON)
		route.Post("/forgot-password", passwords.APISendResetLink)
		route.Post("/reset-password", passwords.APIResetPassword)

		route.Middleware(features.Require{Flag: "api"}).Group(func(route *routing.Router) {
			route.Post("/tokens", apitokens.Store)

			route.Middleware(apitoken.Resolve{}, auth.Via(apitoken.User), authz.LoadUser{}, appmw.LogContext{}, appmw.RequireVerifiedAPI{}, quota.Middleware{}, metering.Middleware{}).Group(func(route *routing.Router) {
				module.MountSharedAPI(route)
				for _, scope := range []module.Scope{module.Tenant, module.Platform} {
					route.Middleware(tenancy.RequireScope{Scope: scope}).Group(func(route *routing.Router) {
						module.MountAPI(route, scope)
					})
				}
			})
		})
	})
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
