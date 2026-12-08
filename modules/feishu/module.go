// Package feishu wires plugins/feishu into the app: a workspace's own Feishu
// group for team alerts and its own Feishu app for sign-in.
package feishu

import (
	laravel "go.laravel.com"
	"go.laravel.com/routing"

	"app/authz"
	"app/internal/features"
	"app/internal/module"
	"app/internal/tenancy"
	feishuplugin "plugins/feishu"
)

var Module = module.Module{
	Name:     "feishu",
	Packages: func() []laravel.Package { return []laravel.Package{feishuplugin.New()} },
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
		route.Put("/settings/feishu-bot", UpdateBot).Name("feishu.bot.update")
		route.Middleware(tenancy.ThrottlePerMinute(5, "feishu-bot-test")).
			Post("/settings/feishu-bot/test", StoreBotTest).Name("feishu.bot.test")
	})
	route.Middleware(authz.Permission{Slug: "security.manage"}, features.Require{Flag: features.SSO}).
		Put("/login-security/feishu", UpdateLogin).Name("feishu.login.update")
}

func platformRoutes(route *routing.Router) {
	route.Middleware(authz.Permission{Slug: "settings.manage"}).Group(func(route *routing.Router) {
		route.Put("/platform/settings/feishu-bot", UpdateBot).Name("platform.feishu.bot.update")
		route.Middleware(tenancy.ThrottlePerMinute(5, "platform-feishu-bot-test")).
			Post("/platform/settings/feishu-bot/test", StoreBotTest).Name("platform.feishu.bot.test")
	})
	route.Middleware(authz.Permission{Slug: "security.manage"}).
		Put("/platform/login-security/feishu", UpdateLogin).Name("platform.feishu.login.update")
}
