// Package approvals is the foundation module that makes money-moving actions
// take two people: once a console turns it on, an action registered with
// RegisterAction waits for someone other than whoever asked for it. Modules
// call Hold where they would act, and their action's Run once it is approved.
package approvals

import (
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/module"
)

const (
	NotifyRequested = "approval.requested"
	NotifyDecided   = "approval.decided"
)

var Module = module.Module{
	Name: "approvals",
	Tenant: module.Console{
		Menus: menus,
		Migrations: []db.Migration{
			{Name: "2026_12_26_130000_create_approvals_table", Run: createApprovalsTable},
		},
		Routes:        routes("approvals."),
		Notifications: []string{NotifyRequested, NotifyDecided},
		Sections:      []module.Section{settingsSection},
	},
	Platform: module.Console{
		Menus:         menus,
		Routes:        routes("platform.approvals."),
		Notifications: []string{NotifyRequested, NotifyDecided},
		Sections:      []module.Section{settingsSection},
	},
}

var menus = []module.MenuItem{
	{Title: "Approvals", Href: "/approvals", Icon: "ShieldCheck", When: showMenu, Section: "Billing", Order: 718},
}

func routes(name string) func(route *routing.Router) {
	return func(route *routing.Router) {
		route.Middleware(approver{}).Group(func(route *routing.Router) {
			route.Get("/approvals", Index).Name(name + "index")
			route.Post("/approvals/{approval}/approval", ApprovalStore).Name(name + "approval.store")
			route.Post("/approvals/{approval}/rejection", RejectionStore).Name(name + "rejection.store")
			route.Delete("/approvals/{approval}", Destroy).Name(name + "destroy")
		})
		// Turning this off lifts a safeguard, so it takes the security permission too.
		route.Middleware(authz.Permission{Slug: "settings.manage"}, authz.Permission{Slug: "security.manage"}).
			Put("/settings/approvals", UpdateSettings).Name(name + "settings.update")
	}
}

// approver lets in whoever may take one of the console's actions.
type approver struct{}

func (approver) Handle(r *web.Request, next web.Next) *web.Response {
	if len(allowed(r)) == 0 {
		return web.Abort(http.StatusForbidden)
	}
	return next(r)
}
