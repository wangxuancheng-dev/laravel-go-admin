package stripewebhook

import (
	"io"
	"net/http"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/internal/features"
	"app/internal/stripebilling"
	"app/internal/tenancy"
	"app/models"
)

func Handle(r *web.Request) *web.Response {
	cfg := stripebilling.FromEnv()
	payload, err := io.ReadAll(r.Body)
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	header := r.Header.Get("Stripe-Signature")
	ev, err := stripebilling.VerifyAndParse(cfg.WebhookSecret, payload, header)
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}

	platform := tenancy.Platform(r)
	cfgPlan := stripebilling.FromEnv()

	switch ev.Type {
	case "checkout.session.completed":
		var sess struct {
			ClientReferenceID string `json:"client_reference_id"`
			Customer          string `json:"customer"`
			Subscription      string `json:"subscription"`
		}
		if err := stripebilling.Object(ev, &sess); err != nil {
			return web.Fail(err)
		}
		code := strings.TrimSpace(sess.ClientReferenceID)
		if code == "" {
			return web.JSON(map[string]string{"received": "true"})
		}
		tenant, err := model.Query[models.Tenant]().Where("code", "=", code).First(platform)
		if err != nil {
			if db.IsNotFound(err) {
				return web.JSON(map[string]string{"received": "true"})
			}
			return web.Fail(err)
		}
		vals := db.Values{"stripe_status": "active"}
		if sess.Customer != "" {
			vals["stripe_customer_id"] = sess.Customer
		}
		if sess.Subscription != "" {
			vals["stripe_subscription_id"] = sess.Subscription
		}
		if err := model.Update(platform, &tenant, vals); err != nil {
			return web.Fail(err)
		}
		if err := tenancy.Forget(platform, tenant); err != nil {
			return web.Fail(err)
		}

	case "customer.subscription.created", "customer.subscription.updated", "customer.subscription.deleted":
		var sub struct {
			Customer string `json:"customer"`
			Status   string `json:"status"`
			Items    struct {
				Data []struct {
					Price struct {
						ID string `json:"id"`
					} `json:"price"`
				} `json:"data"`
			} `json:"items"`
		}
		if err := stripebilling.Object(ev, &sub); err != nil {
			return web.Fail(err)
		}
		customer := strings.TrimSpace(sub.Customer)
		if customer == "" {
			return web.JSON(map[string]string{"received": "true"})
		}
		tenant, err := model.Query[models.Tenant]().Where("stripe_customer_id", "=", customer).First(platform)
		if err != nil {
			if db.IsNotFound(err) {
				return web.JSON(map[string]string{"received": "true"})
			}
			return web.Fail(err)
		}

		plan := tenant.Plan
		if ev.Type == "customer.subscription.deleted" || sub.Status == "canceled" || sub.Status == "unpaid" {
			plan = "free"
		} else if len(sub.Items.Data) > 0 {
			if mapped := cfgPlan.PlanForPrice(sub.Items.Data[0].Price.ID); mapped != "" {
				plan = mapped
			}
		}

		status := sub.Status
		vals := db.Values{
			"stripe_status": status,
		}
		if ev.Type == "customer.subscription.deleted" {
			vals["stripe_subscription_id"] = nil
		}
		if err := model.Update(platform, &tenant, vals); err != nil {
			return web.Fail(err)
		}
		if err := features.SetPlan(platform, &tenant, plan, nil, nil); err != nil {
			return web.Fail(err)
		}
	}

	return web.JSON(map[string]string{"received": "true"})
}
