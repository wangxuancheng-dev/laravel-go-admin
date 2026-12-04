package stripewebhook

import (
	"context"
	"io"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/internal/features"
	"app/internal/stripebilling"
	"app/internal/tenancy"
	"app/models"
)

// Stripe event bodies are small; match the API client cap in stripebilling.
const maxWebhookBody = 2 << 20

func Handle(r *web.Request) *web.Response {
	cfg := stripebilling.FromEnv()
	payload, err := io.ReadAll(io.LimitReader(r.Body, maxWebhookBody+1))
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	if len(payload) > maxWebhookBody {
		return web.Abort(http.StatusRequestEntityTooLarge)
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
			Metadata          struct {
				TenantCode string `json:"tenant_code"`
				Plan       string `json:"plan"`
			} `json:"metadata"`
		}
		if err := stripebilling.Object(ev, &sess); err != nil {
			return web.Fail(err)
		}
		code := strings.TrimSpace(sess.ClientReferenceID)
		if code == "" {
			code = strings.TrimSpace(sess.Metadata.TenantCode)
		}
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
		vals := db.Values{
			"stripe_status":   "active",
			"trial_ends_at":   nil,
			"plan_expires_at": nil,
		}
		if sess.Customer != "" {
			vals["stripe_customer_id"] = sess.Customer
		}
		if sess.Subscription != "" {
			vals["stripe_subscription_id"] = sess.Subscription
		}
		if err := model.Update(platform, &tenant, vals); err != nil {
			return web.Fail(err)
		}
		if plan := features.NormalizePlan(sess.Metadata.Plan); plan != "free" {
			if err := features.ChangePlan(platform, &tenant, plan); err != nil {
				return web.Fail(err)
			}
		} else if err := tenancy.Forget(platform, tenant); err != nil {
			return web.Fail(err)
		}

	case "customer.subscription.created", "customer.subscription.updated", "customer.subscription.deleted":
		var sub struct {
			ID       string `json:"id"`
			Customer string `json:"customer"`
			Status   string `json:"status"`
			Metadata struct {
				TenantCode string `json:"tenant_code"`
				Plan       string `json:"plan"`
			} `json:"metadata"`
			Items struct {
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
		tenant, err := findSubscriptionTenant(platform, customer, strings.TrimSpace(sub.Metadata.TenantCode), ev.Created)
		if err != nil {
			if db.IsNotFound(err) {
				// Customer may arrive before checkout links stripe_customer_id;
				// ask Stripe to retry until metadata or checkout catches up.
				if customer != "" && strings.TrimSpace(sub.Metadata.TenantCode) == "" {
					return web.Abort(http.StatusServiceUnavailable)
				}
				return web.JSON(map[string]string{"received": "true"})
			}
			return web.Fail(err)
		}
		subID := strings.TrimSpace(sub.ID)
		// Ignore events for a stale duplicate subscription so cancelling it
		// cannot wipe an active one already linked on the tenant.
		if tenant.StripeSubscriptionID != nil && *tenant.StripeSubscriptionID != "" &&
			subID != "" && subID != *tenant.StripeSubscriptionID {
			return web.JSON(map[string]string{"received": "true"})
		}

		plan := tenant.Plan
		canceled := ev.Type == "customer.subscription.deleted" || sub.Status == "canceled" || sub.Status == "unpaid"
		if canceled {
			plan = "free"
		} else if len(sub.Items.Data) > 0 {
			if mapped := cfgPlan.PlanForPrice(sub.Items.Data[0].Price.ID); mapped != "" {
				plan = mapped
			}
		} else if mapped := features.NormalizePlan(sub.Metadata.Plan); mapped != "free" {
			plan = mapped
		}

		vals := db.Values{
			"stripe_status": sub.Status,
		}
		if customer != "" && (tenant.StripeCustomerID == nil || *tenant.StripeCustomerID != customer) {
			vals["stripe_customer_id"] = customer
		}
		if subID != "" && (tenant.StripeSubscriptionID == nil || *tenant.StripeSubscriptionID == "") {
			vals["stripe_subscription_id"] = subID
		}
		if ev.Type == "customer.subscription.deleted" {
			vals["stripe_subscription_id"] = nil
		}
		if err := model.Update(platform, &tenant, vals); err != nil {
			return web.Fail(err)
		}
		if canceled {
			// Drop operator/trial deadlines when Stripe ends the paid plan.
			if err := features.SetPlan(platform, &tenant, plan, nil, nil); err != nil {
				return web.Fail(err)
			}
		} else if err := features.ChangePlan(platform, &tenant, plan); err != nil {
			return web.Fail(err)
		}
	}

	return web.JSON(map[string]string{"received": "true"})
}

func findSubscriptionTenant(platform context.Context, customer, tenantCode string, eventCreated int64) (models.Tenant, error) {
	var byCustomer *models.Tenant
	if customer != "" {
		tenant, err := model.Query[models.Tenant]().Where("stripe_customer_id", "=", customer).First(platform)
		if err == nil {
			byCustomer = &tenant
		} else if !db.IsNotFound(err) {
			return models.Tenant{}, err
		}
	}
	if tenantCode != "" {
		tenant, err := model.Query[models.Tenant]().Where("code", "=", tenantCode).First(platform)
		if err != nil {
			if db.IsNotFound(err) {
				if byCustomer != nil {
					// Metadata disagrees with the customer row — refuse rather than
					// update the wrong tenant.
					return models.Tenant{}, &db.NotFoundError{Table: "tenants"}
				}
				return models.Tenant{}, err
			}
			return models.Tenant{}, err
		}
		if byCustomer != nil && byCustomer.ID != tenant.ID {
			return models.Tenant{}, &db.NotFoundError{Table: "tenants"}
		}
		// Code-only match with a customer Stripe doesn't already link: refuse
		// when the tenant was created after the event (reused tenant code).
		if byCustomer == nil && customer != "" && eventCreated > 0 &&
			tenant.CreatedAt.After(time.Unix(eventCreated, 0)) {
			return models.Tenant{}, &db.NotFoundError{Table: "tenants"}
		}
		return tenant, nil
	}
	if byCustomer != nil {
		return *byCustomer, nil
	}
	return models.Tenant{}, &db.NotFoundError{Table: "tenants"}
}
