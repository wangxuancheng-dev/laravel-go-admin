package dashboard

import (
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/authz"
	"app/internal/softdelete"
	"app/models"
	"app/modules/settings"
)

func Show(r *web.Request) *web.Response {
	users, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).Count(r)
	if err != nil {
		return web.Fail(err)
	}
	roles, err := model.Query[models.Role]().Scope(softdelete.Alive[models.Role]).Count(r)
	if err != nil {
		return web.Fail(err)
	}

	siteName, _ := settings.Get(r, settings.KeySiteName, "")
	checklist := []map[string]any{
		{"key": "invite", "done": users > 1, "href": "/users", "label": "Invite a teammate"},
		{"key": "roles", "done": roles > 2, "href": "/roles", "label": "Review roles and permissions"},
		{"key": "settings", "done": siteName != "" && siteName != "Laravel Go Admin", "href": "/settings", "label": "Set workspace name"},
		{"key": "api", "done": false, "href": "/api-tokens", "label": "Create an API token", "optional": true},
	}
	if authz.Can(r, "api.manage") {
		tokens, _ := model.Query[models.PersonalAccessToken]().Count(r)
		checklist[3]["done"] = tokens > 0
	}

	showOnboarding := false
	for _, item := range checklist {
		if optional, _ := item["optional"].(bool); optional {
			continue
		}
		if done, _ := item["done"].(bool); !done {
			showOnboarding = true
			break
		}
	}

	stats := map[string]int{"users": users, "roles": roles}
	if authz.Can(r, "users.view") {
		online, err := actions.CountOnline(r)
		if err != nil {
			return web.Fail(err)
		}
		stats["online"] = online
	}

	return inertia.Render("admin/Dashboard", inertia.Props{
		"stats":           stats,
		"onboarding":      checklist,
		"show_onboarding": showOnboarding,
	})
}
