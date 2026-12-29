// Package push wires plugins/push into the app: notifications to the phones
// members run a workspace's own app on, through the workspace's own Apple,
// Firebase and JPush accounts.
package push

import (
	laravel "go.laravel.com"
	"go.laravel.com/routing"

	"app/authz"
	"app/internal/module"
	pushplugin "plugins/push"
)

var Module = module.Module{
	Name:     "push",
	Packages: func() []laravel.Package { return []laravel.Package{pushplugin.New()} },
	Tenant: module.Console{
		Routes:   routes,
		Sections: []module.Section{accountsSection},
	},
	MemberPush: &module.MemberPush{
		Providers: []string{pushplugin.APNs, pushplugin.FCM, pushplugin.JPush},
		Send:      send,
	},
}

func routes(route *routing.Router) {
	route.Middleware(authz.Permission{Slug: "settings.manage"}).
		Put("/settings/push", UpdateAccounts).Name("push.accounts.update")
}
