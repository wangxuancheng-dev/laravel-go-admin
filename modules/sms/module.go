// Package sms wires plugins/sms into the app: an SMS code as another way to
// sign in and to reset a password, with each account's verified number kept
// in sms_phones, and text alerts to a workspace's number and the operators'.
package sms

import (
	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/routing"

	"app/authz"
	"app/internal/module"
	"app/internal/tenancy"
	smsplugin "plugins/sms"
)

func smsPackage() laravel.Package {
	p := smsplugin.New()
	p.SetResolver(resolveGateway)
	return p
}

var Module = module.Module{
	Name:        "sms",
	Packages:    func() []laravel.Package { return []laravel.Package{smsPackage()} },
	GuestRoutes: guestRoutes,
	Tenant: module.Console{
		Migrations: []db.Migration{
			{Name: "2026_12_08_130000_create_sms_phones_table", Run: createPhonesTable},
		},
		Routes:   routes,
		Sections: []module.Section{loginSection, resetSection, profileSection, settingsSection},
	},
	Platform: module.Console{
		Routes:   platformRoutes,
		Sections: []module.Section{loginSection, resetSection, profileSection, platformSettingsSection},
	},
	GroupChannels: []module.GroupChannel{alertChannel},
	PhoneCodes:    phoneCodes,
}

func guestRoutes(route *routing.Router) {
	route.Middleware(tenancy.ThrottlePerMinute(20, "sms-guest")).Group(func(route *routing.Router) {
		route.Post("/sms/login/code", StoreLoginCode).Name("sms.login.code")
		route.Post("/sms/login", StoreLogin).Name("sms.login")
		route.Post("/sms/password/code", StoreResetCode).Name("sms.password.code")
		route.Put("/sms/password", UpdateReset).Name("sms.password.update")
	})
}

func routes(route *routing.Router) {
	phoneRoutes(route, "", "")
	route.Middleware(authz.Permission{Slug: "settings.manage"}).Group(func(route *routing.Router) {
		route.Put("/settings/sms", UpdateAlerts).Name("sms.alerts.update")
		route.Middleware(tenancy.ThrottlePerMinute(5, "sms-alert-test")).
			Post("/settings/sms/test", StoreAlertTest).Name("sms.alerts.test")
	})
	route.Middleware(authz.Permission{Slug: "security.manage"}).
		Put("/settings/sms-gateway", UpdateGateway).Name("sms.gateway.update")
}

func platformRoutes(route *routing.Router) {
	phoneRoutes(route, "/platform", "platform.")
	route.Middleware(authz.Permission{Slug: "settings.manage"}).Group(func(route *routing.Router) {
		route.Put("/platform/settings/sms", UpdateAlerts).Name("platform.sms.alerts.update")
		route.Middleware(tenancy.ThrottlePerMinute(5, "platform-sms-alert-test")).
			Post("/platform/settings/sms/test", StoreAlertTest).Name("platform.sms.alerts.test")
	})
	route.Middleware(authz.Permission{Slug: "security.manage"}).
		Put("/platform/settings/sms-gateway", UpdateGateway).Name("platform.sms.gateway.update")
}

func phoneRoutes(route *routing.Router, prefix, name string) {
	route.Post(prefix+"/profile/phone/code", StoreBindCode).Name(name + "sms.phone.code")
	route.Put(prefix+"/profile/phone", UpdatePhone).Name(name + "sms.phone.update")
	route.Delete(prefix+"/profile/phone", DestroyPhone).Name(name + "sms.phone.destroy")
}
