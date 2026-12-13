package dashboard

import (
	"context"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/task"
	"go.laravel.com/web"

	"app/actions"
	"app/authz"
	"app/internal/daily"
	"app/internal/features"
	"app/internal/metering"
	"app/internal/softdelete"
	"app/models"
	"app/modules/settings"
)

// signupDays is how far back the sign-up chart reaches. The API chart shows
// every day metering keeps.
const signupDays = 30

type trends struct {
	Signups []daily.Point `json:"signups"`
	API     []daily.Point `json:"api,omitempty"`
}

func Show(r *web.Request) *web.Response {
	var users, roles, tokens, online int
	var siteName string
	canAPI := authz.Can(r, "api.manage")
	canUsers := authz.Can(r, "users.view")

	g := task.NewGroup(r)
	g.Go(func(ctx context.Context) (err error) {
		users, err = model.Query[models.User]().Scope(softdelete.Alive[models.User]).Count(ctx)
		return err
	})
	g.Go(func(ctx context.Context) (err error) {
		roles, err = model.Query[models.Role]().Scope(softdelete.Alive[models.Role]).Count(ctx)
		return err
	})
	g.Go(func(ctx context.Context) error {
		siteName, _ = settings.Get(ctx, settings.KeySiteName, "")
		return nil
	})
	if canAPI {
		g.Go(func(ctx context.Context) (err error) {
			tokens, err = model.Query[models.PersonalAccessToken]().Count(ctx)
			return err
		})
	}
	if canUsers {
		g.Go(func(ctx context.Context) (err error) {
			online, err = actions.CountOnline(ctx)
			return err
		})
	}
	if err := g.Wait(); err != nil {
		return web.Fail(err)
	}

	checklist := []map[string]any{
		{"key": "invite", "done": users > 1, "href": "/users", "label": "Invite a teammate"},
		{"key": "roles", "done": roles > 2, "href": "/roles", "label": "Review roles and permissions"},
		{"key": "settings", "done": siteName != "" && siteName != "Laravel Go Admin", "href": "/settings", "label": "Set workspace name"},
		{"key": "api", "done": canAPI && tokens > 0, "href": "/api-tokens", "label": "Create an API token", "optional": true},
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
	if canUsers {
		stats["online"] = online
	}

	return inertia.Render("admin/Dashboard", inertia.Props{
		"stats":           stats,
		"onboarding":      checklist,
		"show_onboarding": showOnboarding,
		"trends": inertia.Defer(func(ctx context.Context) (trends, error) {
			return loadTrends(ctx, canAPIUsage(r))
		}),
	})
}

func canAPIUsage(r *web.Request) bool {
	return features.Enabled(r, features.API) && authz.Can(r, "usage.view")
}

func loadTrends(ctx context.Context, withAPI bool) (trends, error) {
	signups, err := daily.Created(ctx, model.Query[models.User](), signupDays)
	if err != nil {
		return trends{}, err
	}
	out := trends{Signups: signups}
	if withAPI {
		out.API = metering.Daily(ctx, metering.KeepDays)
	}
	return out, nil
}
