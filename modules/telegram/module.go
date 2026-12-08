// Package telegram wires plugins/telegram into the app: a workspace's own
// Telegram chat for team alerts, and the operators' chat in platform Settings.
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
	Platform: module.Console{
		Routes:   platformRoutes,
		Sections: []module.Section{platformChatSection},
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

func platformRoutes(route *routing.Router) {
	route.Middleware(authz.Permission{Slug: "settings.manage"}).Group(func(route *routing.Router) {
		route.Put("/platform/settings/telegram", UpdateChat).Name("platform.telegram.chat.update")
		route.Middleware(tenancy.ThrottlePerMinute(5, "platform-telegram-chat-test")).
			Post("/platform/settings/telegram/test", StoreChatTest).Name("platform.telegram.chat.test")
	})
}
