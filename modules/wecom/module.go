// Package wecom wires plugins/wecom into the app: a workspace's own WeCom
// group for team alerts and its own WeCom app for sign-in.
package wecom

import (
	laravel "go.laravel.com"
	"go.laravel.com/routing"

	"app/authz"
	"app/internal/features"
	"app/internal/module"
	"app/internal/tenancy"
	wecomplugin "plugins/wecom"
)

var Module = module.Module{
	Name:     "wecom",
	Packages: func() []laravel.Package { return []laravel.Package{wecomplugin.New()} },
	Tenant: module.Console{
		Routes:   routes,
		Sections: []module.Section{botSection, loginSection},
	},
	Platform: module.Console{
		Routes:   platformRoutes,
		Sections: []module.Section{platformBotSection, platformLoginSection},
	},
	GroupChannels:  []module.GroupChannel{botChannel},
	LoginProviders: []module.LoginProvider{workspaceLogin},
}

func routes(route *routing.Router) {
	route.Middleware(authz.Permission{Slug: "settings.manage"}).Group(func(route *routing.Router) {
		route.Put("/settings/wecom-bot", UpdateBot).Name("wecom.bot.update")
		route.Middleware(tenancy.ThrottlePerMinute(5, "wecom-bot-test")).
			Post("/settings/wecom-bot/test", StoreBotTest).Name("wecom.bot.test")
	})
	route.Middleware(authz.Permission{Slug: "security.manage"}, features.Require{Flag: features.SSO}).
		Put("/login-security/wecom", UpdateLogin).Name("wecom.login.update")
}

func platformRoutes(route *routing.Router) {
	route.Middleware(authz.Permission{Slug: "settings.manage"}).Group(func(route *routing.Router) {
		route.Put("/platform/settings/wecom-bot", UpdateBot).Name("platform.wecom.bot.update")
		route.Middleware(tenancy.ThrottlePerMinute(5, "platform-wecom-bot-test")).
			Post("/platform/settings/wecom-bot/test", StoreBotTest).Name("platform.wecom.bot.test")
	})
	route.Middleware(authz.Permission{Slug: "security.manage"}).
		Put("/platform/login-security/wecom", UpdateLogin).Name("platform.wecom.login.update")
}
