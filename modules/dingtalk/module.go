// Package dingtalk wires plugins/dingtalk into the app: a workspace's own
// DingTalk group for team alerts and its own DingTalk app for sign-in.
package dingtalk

import (
	laravel "go.laravel.com"
	"go.laravel.com/routing"

	"app/authz"
	"app/internal/features"
	"app/internal/module"
	"app/internal/tenancy"
	dingtalkplugin "plugins/dingtalk"
)

var Module = module.Module{
	Name:     "dingtalk",
	Packages: func() []laravel.Package { return []laravel.Package{dingtalkplugin.New()} },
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
		route.Put("/settings/dingtalk-bot", UpdateBot).Name("dingtalk.bot.update")
		route.Middleware(tenancy.ThrottlePerMinute(5, "dingtalk-bot-test")).
			Post("/settings/dingtalk-bot/test", StoreBotTest).Name("dingtalk.bot.test")
	})
	route.Middleware(authz.Permission{Slug: "security.manage"}, features.Require{Flag: features.SSO}).
		Put("/login-security/dingtalk", UpdateLogin).Name("dingtalk.login.update")
}

func platformRoutes(route *routing.Router) {
	route.Middleware(authz.Permission{Slug: "settings.manage"}).Group(func(route *routing.Router) {
		route.Put("/platform/settings/dingtalk-bot", UpdateBot).Name("platform.dingtalk.bot.update")
		route.Middleware(tenancy.ThrottlePerMinute(5, "platform-dingtalk-bot-test")).
			Post("/platform/settings/dingtalk-bot/test", StoreBotTest).Name("platform.dingtalk.bot.test")
	})
	route.Middleware(authz.Permission{Slug: "security.manage"}).
		Put("/platform/login-security/dingtalk", UpdateLogin).Name("platform.dingtalk.login.update")
}
