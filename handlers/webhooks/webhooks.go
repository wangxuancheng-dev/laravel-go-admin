package webhooks

import (
	"context"
	"net/url"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/internal/i18n"
	"app/internal/module"
	"app/internal/safeurl"
	"app/internal/tenancy"
	"app/jobs"
)

type IndexQuery struct {
	Status string `json:"status"`
}

func (q *IndexQuery) Rules() validation.Rules {
	return validation.For(q, rule.Field(&q.Status, rule.In("", "success", "failed")))
}

type Form struct {
	URL    string `json:"url"`
	Events string `json:"events"`
}

func (f *Form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.URL, rule.Required, rule.Max(500), rule.Func(validWebhookURL)),
		rule.Field(&f.Events, rule.Max(255)),
	)
}

func validWebhookURL(ctx context.Context, field validation.Field) error {
	raw := strings.TrimSpace(field.String())
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return field.Fail("The url field must be a valid URL.")
	}
	cfg := config.From(ctx)
	httpsOnly := cfg != nil && cfg.App.Env == config.Production
	switch parsed.Scheme {
	case "https":
	case "http":
		if httpsOnly {
			return field.Fail("Use an HTTPS URL.")
		}
	default:
		return field.Fail("The url field must be a valid URL.")
	}
	if err := safeurl.CheckHTTP(raw); err != nil {
		return field.Fail(err.Error())
	}
	return nil
}

func Index(r *web.Request) *web.Response {
	q, err := r.Query[IndexQuery]()
	if err != nil {
		return web.Fail(err)
	}
	items, err := actions.ListWebhooks(r)
	if err != nil {
		return web.Fail(err)
	}
	deliveries, err := actions.WebhookDeliveriesQuery(q.Status).CursorPaginate(r, r.Page(20))
	if err != nil {
		return web.Fail(err)
	}
	if r.ExpectsJSON() {
		return web.JSON(map[string]any{"data": items, "deliveries": deliveries})
	}
	return inertia.Render("admin/webhooks/Index", inertia.Props{
		"webhooks":   items,
		"deliveries": deliveries.WithQueryString(),
		"status":     q.Status,
		"secret":     r.Session().Get("webhook_secret"),
		"events":     module.WebhookEvents(module.Tenant),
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
	i18n.Flash(r, "status", "Webhook created. Copy the signing secret now.")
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
	i18n.Flash(r, "status", "Webhook deleted.")
	return web.Redirect(tenancy.Path(r, "/webhooks"))
}

func RotateSecret(r *web.Request) *web.Response {
	id, err := r.PathInt("webhook")
	if err != nil {
		return web.Fail(auth.Deny("Webhook not found."))
	}
	_, secret, err := actions.RotateWebhookSecret(r, id)
	if err != nil {
		return web.Fail(err)
	}
	if r.ExpectsJSON() {
		return web.JSON(map[string]any{"id": id, "secret": secret})
	}
	r.Session().Flash("webhook_secret", secret)
	i18n.Flash(r, "status", "Webhook signing secret rotated. Copy it now.")
	return web.Redirect(tenancy.Path(r, "/webhooks"))
}

func SendTest(r *web.Request) *web.Response {
	id, err := r.PathInt("webhook")
	if err != nil {
		return web.Fail(auth.Deny("Webhook not found."))
	}
	if err := jobs.SendTestWebhook(r, id); err != nil {
		return web.Fail(err)
	}
	if r.ExpectsJSON() {
		return web.NoContent()
	}
	i18n.Flash(r, "status", "Test event queued. Its result appears under recent deliveries.")
	return web.Redirect(tenancy.Path(r, "/webhooks"))
}

func RetryDelivery(r *web.Request) *web.Response {
	id, err := r.PathInt("delivery")
	if err != nil {
		return web.Fail(auth.Deny("Delivery not found."))
	}
	delivery, err := actions.FindWebhookDelivery(r, id)
	if err != nil {
		return web.Fail(err)
	}
	if err := jobs.RetryDelivery(r, delivery); err != nil {
		return web.Fail(err)
	}
	if r.ExpectsJSON() {
		return web.NoContent()
	}
	i18n.Flash(r, "status", "Webhook delivery queued for retry.")
	return web.Redirect(tenancy.Path(r, "/webhooks"))
}
