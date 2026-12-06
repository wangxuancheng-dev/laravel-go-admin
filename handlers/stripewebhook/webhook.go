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
	features.EnsureLoaded(platform)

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
		// Retried checkout for a deleted tenant must not attach to a reused code.
		if ev.Created > 0 && tenant.CreatedAt.After(time.Unix(ev.Created, 0)) {
			return web.JSON(map[string]string{"received": "true"})
		}
		if sess.Customer != "" && tenant.StripeCustomerID != nil && *tenant.StripeCustomerID != "" &&
			*tenant.StripeCustomerID != sess.Customer {
			return web.JSON(map[string]string{"received": "true"})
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
		if plan := features.NormalizePlan(sess.Metadata.Plan); plan != models.FreePlan {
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
		linked := tenant.StripeSubscriptionID != nil && *tenant.StripeSubscriptionID != ""
		// After delete cleared the link, a late updated must not re-attach the
		// old subscription; only created/checkout may establish a new one.
		if ev.Type == "customer.subscription.updated" && !linked && subID != "" {
			return web.JSON(map[string]string{"received": "true"})
		}

		plan := tenant.Plan
		inactive := ev.Type == "customer.subscription.deleted" ||
			sub.Status == "canceled" || sub.Status == "unpaid" ||
			sub.Status == "incomplete_expired" || sub.Status == "paused"
		if inactive {
			plan = models.FreePlan
		} else if len(sub.Items.Data) > 0 {
			if mapped := features.PlanForPrice(platform, sub.Items.Data[0].Price.ID); mapped != "" {
				plan = mapped
			}
		} else if mapped := features.NormalizePlan(sub.Metadata.Plan); mapped != models.FreePlan {
			plan = mapped
		}

		vals := db.Values{
			"stripe_status": sub.Status,
		}
		if customer != "" && (tenant.StripeCustomerID == nil || *tenant.StripeCustomerID != customer) {
			vals["stripe_customer_id"] = customer
		}
		if subID != "" && !linked {
			vals["stripe_subscription_id"] = subID
		}
		// Dead subscriptions only: keep the ID for unpaid/paused so a later
		// updated can match, and checkout stays blocked until Stripe ends it.
		if ev.Type == "customer.subscription.deleted" || sub.Status == "incomplete_expired" {
			vals["stripe_subscription_id"] = nil
		}
		if err := model.Update(platform, &tenant, vals); err != nil {
			return web.Fail(err)
		}
		if inactive {
			// Drop operator/trial deadlines when Stripe ends or pauses the paid plan.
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
		if byCustomer == nil && customer != "" {
			// Code-only match must not overwrite a different Stripe customer.
			if tenant.StripeCustomerID != nil && *tenant.StripeCustomerID != "" &&
				*tenant.StripeCustomerID != customer {
				return models.Tenant{}, &db.NotFoundError{Table: "tenants"}
			}
			// Refuse when the tenant was created after the event (reused tenant code).
			if eventCreated > 0 && tenant.CreatedAt.After(time.Unix(eventCreated, 0)) {
				return models.Tenant{}, &db.NotFoundError{Table: "tenants"}
			}
		}
		return tenant, nil
	}
	if byCustomer != nil {
		return *byCustomer, nil
	}
	return models.Tenant{}, &db.NotFoundError{Table: "tenants"}
}
