package routes

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/authz"
	"app/handlers/crawlers"
	"app/handlers/impersonation"
	"app/handlers/passwords"
	"app/handlers/registrations"
	"app/handlers/sessions"
	"app/handlers/sociallogin"
	"app/handlers/twofactor"
	"app/handlers/verification"
	"app/handlers/webauthn"
	"app/handlers/welcome"
	"app/internal/module"
	"app/internal/tenancy"
	appmw "app/middleware"
	"app/models"
	"app/oplog"
)

func Web(route *routing.Router, cfg *config.Config) {
	// Module OpenWeb: signed provider callbacks (web stack, outside IP allowlist).
	module.MountOpenWeb(route)
	route.Middleware(tenancy.RequireScope{Scope: module.Tenant}, tenancy.RequirePurpose{Purpose: models.DomainPublic}, tenancy.ThrottlePerMinute(PublicPerMinute, "public"), appmw.SearchIndexing{}).
		Group(module.MountPublic)
	route.Middleware(tenancy.ThrottlePerMinute(PublicPerMinute, "public"), appmw.SearchIndexing{}).Group(func(route *routing.Router) {
		route.Get("/", welcome.Index).Name("home")
		route.Get("/robots.txt", crawlers.Robots).Name("public.robots")
		route.Get("/sitemap.xml", crawlers.Sitemap).Name("public.sitemap")
		route.Middleware(tenancy.RequirePurpose{Purpose: models.DomainPublic}).Group(module.MountSharedPublic)
	})

	route.Middleware(appmw.NoIndex{}, tenancy.RequirePurpose{Purpose: models.DomainConsole}, appmw.IPAllowlist{}).Group(func(route *routing.Router) {
		route.Middleware(authz.RedirectIfAuthenticated{}).Group(func(route *routing.Router) {
			route.Get("/login", sessions.Create).Name("login")
			route.Post("/login", sessions.Store)

			route.Get("/two-factor/challenge", twofactor.Challenge).Name("two-factor.challenge")
			route.Post("/two-factor/challenge", twofactor.Verify)

			route.Post("/passkeys/login/options", webauthn.LoginOptions).Name("passkeys.login.options")
			route.Post("/passkeys/login/conditional-options", webauthn.ConditionalLoginOptions).Name("passkeys.login.conditional")
			route.Post("/passkeys/login", webauthn.LoginFinish).Name("passkeys.login")

			route.Get("/auth/{provider}/redirect", sociallogin.Redirect).Name("social.redirect")
			route.Get("/auth/{provider}/callback", sociallogin.Callback).Name("social.callback")

			route.Get("/register", registrations.Create).Name("register")
			route.Post("/register", registrations.Store)

			route.Get("/forgot-password", passwords.ShowForgotPassword).Name("password.request")
			route.Post("/forgot-password", passwords.SendResetLink)
			route.Get("/reset-password/{token}", passwords.ShowResetPassword).Name("password.reset")
			route.Post("/reset-password", passwords.ResetPassword)

			module.MountGuest(route)
		})

		route.Get("/impersonate/{code}", impersonation.ShowConfirm).Name("impersonation.consume")
		route.Post("/impersonate/{code}", impersonation.Consume).Name("impersonation.consume.submit")

		route.Post("/login/again", sessions.Again).Name("login.again")

		route.Middleware(appmw.RefuseGuestStreams{}, auth.Authenticate{}, oplog.Middleware{}).Group(func(route *routing.Router) {
			route.Post("/logout", sessions.Destroy).Name("logout")
			route.Post("/impersonation/leave", impersonation.Leave).Name("impersonation.leave")

			route.Get("/email/verify", verification.Notice).Name("verification.notice")
			route.Post("/email/verification-notification", verification.Resend).
				Middleware(tenancy.ThrottlePerMinute(6, "verification-resend"))
			route.Put("/email/verification-address", verification.Update).
				Middleware(tenancy.ThrottlePerMinute(6, "verification-address"))
			route.Get("/email/verify/{id}/{hash}", verification.Verify).Name("verification.verify").
				Middleware(tenancy.ThrottlePerMinute(6, "verification-verify"))

			route.Middleware(appmw.RequireVerifiedEmail{}, appmw.RequireTwoFactor{}).Group(func(route *routing.Router) {
				for _, scope := range []module.Scope{module.Tenant, module.Platform} {
					route.Middleware(tenancy.RequireScope{Scope: scope}).Group(func(route *routing.Router) {
						route.Get(scope.Path(""), welcome.Show)
						module.Mount(route, scope)
					})
				}
			})
		})
	})

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
