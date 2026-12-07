// Package telegram wires plugins/telegram into the app: a workspace's own
// Telegram chat for team alerts, and the operators' chat in env.
package telegram

import (
	laravel "go.laravel.com"
	"go.laravel.com/routing"

	"app/authz"
	"app/internal/module"
	"app/internal/tenancy"
	telegramplugin "plugins/telegram"
)

var Module = module.Module{
	Name:     "telegram",
	Packages: func() []laravel.Package { return []laravel.Package{telegramplugin.New()} },
	Tenant: module.Console{
		Routes:   routes,
		Sections: []module.Section{chatSection},
	},
	GroupChannels: []module.GroupChannel{chatChannel},
}

func routes(route *routing.Router) {
	route.Middleware(authz.Permission{Slug: "settings.manage"}).Group(func(route *routing.Router) {
		route.Put("/settings/telegram", UpdateChat).Name("telegram.chat.update")
		route.Middleware(tenancy.ThrottlePerMinute(5, "telegram-chat-test")).
			Post("/settings/telegram/test", StoreChatTest).Name("telegram.chat.test")
	})
}
