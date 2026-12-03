package apiclients

import (
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
)

type Issue struct {
	Name   string `json:"name"`
	Scopes string `json:"scopes"`
}

func (f *Issue) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(100)),
		rule.Field(&f.Scopes, rule.Max(255)),
	)
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Issue]()
	if err != nil {
		return web.Fail(err)
	}
	plain, client, err := actions.IssueAPIClient(r, form.Name, form.Scopes)
	if err != nil {
		return web.Fail(err)
	}
	return web.Created(map[string]any{
		"key":        plain,
		"id":         client.ID,
		"name":       client.Name,
		"scopes":     client.Scopes,
		"created_at": client.CreatedAt,
	})
}

func Index(r *web.Request) *web.Response {
	clients, err := actions.ListAPIClients(r)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"data": clients})
}
