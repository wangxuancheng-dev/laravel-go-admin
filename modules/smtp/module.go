// Package smtp wires plugins/smtp into the app: the platform's SMTP mailer
// (Settings pool, else MAIL_MAILER / env SMTP_HOST), and a workspace's own
// mail servers (Settings; round-robin with fail-over).
package smtp

import (
	laravel "go.laravel.com"
	"go.laravel.com/routing"

	"app/authz"
	"app/internal/features"
	"app/internal/module"
	"app/internal/tenancy"
	smtpplugin "plugins/smtp"
)

// CustomMail lets a workspace send its email through its own server.
const CustomMail = "custom_mail"

var Module = module.Module{
	Name:     "smtp",
	Packages: func() []laravel.Package { return []laravel.Package{smtpplugin.New()} },
	Features: []module.Feature{{Slug: CustomMail, Name: "Custom mail server", Tiers: []string{"enterprise"}}},
	Tenant: module.Console{
		Routes:   routes,
		Sections: []module.Section{serverSection},
	},
	Platform: module.Console{
		Routes:   platformRoutes,
		Sections: []module.Section{platformServerSection},
		Checks:   []module.Check{{Group: "Mail", Name: "Mail servers", Run: platformCheck}},
	},
	WorkspaceMail: send,
	PlatformMail:  sendPlatform,
}

// A mail server sees every password reset link, so it takes the permission
// that guards sign-in too.
func routes(route *routing.Router) {
	route.Middleware(
		authz.Permission{Slug: "settings.manage"},
		authz.Permission{Slug: "security.manage"},
		features.Require{Flag: CustomMail},
	).Group(func(route *routing.Router) {
		route.Put("/settings/mail-server", UpdateServer).Name("smtp.server.update")
		route.Middleware(tenancy.ThrottlePerMinute(5, "mail-server-test")).
			Post("/settings/mail-server/test", StoreServerTest).Name("smtp.server.test")
	})
}

func platformRoutes(route *routing.Router) {
	route.Middleware(
		authz.Permission{Slug: "settings.manage"},
		authz.Permission{Slug: "security.manage"},
	).Group(func(route *routing.Router) {
		route.Put("/platform/settings/mail-server", UpdateServer).Name("platform.smtp.server.update")
		route.Middleware(tenancy.ThrottlePerMinute(5, "platform-mail-server-test")).
			Post("/platform/settings/mail-server/test", StoreServerTest).Name("platform.smtp.server.test")
	})
}
