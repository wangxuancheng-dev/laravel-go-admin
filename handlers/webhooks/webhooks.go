package webhooks

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/internal/tenancy"
)

type Form struct {
	URL    string `json:"url"`
	Events string `json:"events"`
}

func (f *Form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.URL, rule.Required, rule.URLSchemes("https", "http"), rule.Max(500)),
		rule.Field(&f.Events, rule.Max(255)),
	)
}

func Index(r *web.Request) *web.Response {
	items, err := actions.ListWebhooks(r)
	if err != nil {
		return web.Fail(err)
	}
	if r.ExpectsJSON() {
		return web.JSON(map[string]any{"data": items})
	}
	return inertia.Render("admin/webhooks/Index", inertia.Props{
		"webhooks": items,
		"secret":   r.Session().Get("webhook_secret"),
	})
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}
	endpoint, secret, err := actions.CreateWebhook(r, form.URL, form.Events)
	if err != nil {
		return web.Fail(err)
	}
	if r.ExpectsJSON() {
		return web.Created(map[string]any{
			"id": endpoint.ID, "url": endpoint.URL, "events": endpoint.Events, "secret": secret,
		})
	}
	r.Session().Flash("webhook_secret", secret)
	r.Session().Flash("status", "Webhook created. Copy the signing secret now.")
	return web.Redirect(tenancy.Path(r, "/webhooks"))
}

func Destroy(r *web.Request) *web.Response {
	id, err := r.PathInt("webhook")
	if err != nil {
		return web.Fail(auth.Deny("Webhook not found."))
	}
	if err := actions.DeleteWebhook(r, id); err != nil {
		return web.Fail(err)
	}
	if r.ExpectsJSON() {
		return web.NoContent()
	}
	r.Session().Flash("status", "Webhook deleted.")
	return web.Redirect(tenancy.Path(r, "/webhooks"))
}
