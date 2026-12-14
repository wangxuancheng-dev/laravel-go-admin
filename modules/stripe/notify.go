package stripe

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/internal/features"
	"app/internal/module"
	"app/internal/tenancy"
	"app/models"
	"app/modules/payments"
	stripeplugin "plugins/stripe"
)

const maxWebhookBody = 2 << 20

func notify(r *web.Request) (module.PaymentNotifyResult, error) {
	payload, err := io.ReadAll(io.LimitReader(r.Body, maxWebhookBody+1))
	if err != nil {
		return module.PaymentNotifyResult{}, err
	}
	if len(payload) > maxWebhookBody {
		return module.PaymentNotifyResult{Response: web.Abort(http.StatusRequestEntityTooLarge)}, nil
	}
	header := r.Header.Get("Stripe-Signature")
	ev, err := verifyWithPlatformSecrets(r, payload, header)
	if err != nil {
		return module.PaymentNotifyResult{}, err
	}

	platform := tenancy.Platform(r)
	features.EnsureLoaded(platform)

	var updates []module.PaymentUpdate
	switch ev.Type {
	case "checkout.session.completed":
		updates, err = applyCheckout(platform, ev)
	case "customer.subscription.created", "customer.subscription.updated", "customer.subscription.deleted":
		err = applySubscription(platform, ev)
	}
	if err == errRetry {
		return module.PaymentNotifyResult{Response: web.Abort(http.StatusServiceUnavailable)}, nil
	}
	if err != nil {
		return module.PaymentNotifyResult{}, err
	}
	return module.PaymentNotifyResult{
		Updates:  updates,
		Response: web.JSON(map[string]string{"received": "true"}),
	}, nil
}

func verifyWithPlatformSecrets(r *web.Request, payload []byte, header string) (stripeplugin.Event, error) {
	platform := tenancy.Platform(r)
	list, err := payments.ActiveCredentialParamsList(platform, providerName)
	if err != nil {
		return stripeplugin.Event{}, err
	}
	if len(list) == 0 {
		return stripeplugin.Event{}, fmt.Errorf("stripe: no active credentials (configure Payments → Credentials)")
	}
	var last error
	for _, params := range list {
		secret := strings.TrimSpace(params["webhook_secret"])
		if secret == "" {
			continue
		}
		ev, verr := stripeplugin.VerifyAndParse(secret, payload, header)
		if verr == nil {
			return ev, nil
		}
		last = verr
	}
	if last == nil {
		last = fmt.Errorf("stripe: webhook secret missing on credentials")
	}
	return stripeplugin.Event{}, last
}

type errString string

func (e errString) Error() string { return string(e) }

func applyCheckout(platform context.Context, ev stripeplugin.Event) ([]module.PaymentUpdate, error) {
	var sess struct {
		ID                string `json:"id"`
		ClientReferenceID string `json:"client_reference_id"`
		Customer          string `json:"customer"`
		Subscription      string `json:"subscription"`
		Metadata          struct {
			TenantCode string `json:"tenant_code"`
			Plan       string `json:"plan"`
			PaymentID  string `json:"payment_id"`
		} `json:"metadata"`
	}
	if err := stripeplugin.Object(ev, &sess); err != nil {
		return nil, err
	}
	code := strings.TrimSpace(sess.ClientReferenceID)
	if code == "" {
		code = strings.TrimSpace(sess.Metadata.TenantCode)
	}
	var updates []module.PaymentUpdate
	if paymentID, _ := strconv.ParseInt(strings.TrimSpace(sess.Metadata.PaymentID), 10, 64); paymentID > 0 {
		updates = append(updates, module.PaymentUpdate{
			PaymentID:   paymentID,
			ProviderRef: sess.ID,
			Status:      payments.StatusPaid,
		})
	} else if sess.ID != "" {
		updates = append(updates, module.PaymentUpdate{
			ProviderRef: sess.ID,
			Status:      payments.StatusPaid,
		})
	}
	if code == "" {
		return updates, nil
	}
	tenant, err := model.Query[models.Tenant]().Where("code", "=", code).First(platform)
	if err != nil {
		if db.IsNotFound(err) {
			return updates, nil
		}
		return nil, err
	}
	// Retried checkout for a deleted tenant must not attach to a reused code.
	if ev.Created > 0 && tenant.CreatedAt.After(time.Unix(ev.Created, 0)) {
		return updates, nil
	}
	if sess.Customer != "" && tenant.StripeCustomerID != nil && *tenant.StripeCustomerID != "" &&
		*tenant.StripeCustomerID != sess.Customer {
		return updates, nil
	}
	vals := db.Values{"stripe_status": "active"}
	if sess.Customer != "" {
		vals["stripe_customer_id"] = sess.Customer
	}
	if sess.Subscription != "" {
		vals["stripe_subscription_id"] = sess.Subscription
	}
	if err := model.Update(platform, &tenant, vals); err != nil {
		return nil, err
	}
	if plan := features.NormalizePlan(platform, sess.Metadata.Plan); plan != models.FreePlan {
		if err := features.ChangePlan(platform, &tenant, plan); err != nil {
			return nil, err
		}
	} else if err := tenancy.Forget(platform, tenant); err != nil {
		return nil, err
	}
	return updates, nil
}

func applySubscription(platform context.Context, ev stripeplugin.Event) error {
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
	if err := stripeplugin.Object(ev, &sub); err != nil {
		return err
	}
	customer := strings.TrimSpace(sub.Customer)
	tenant, err := findSubscriptionTenant(platform, customer, strings.TrimSpace(sub.Metadata.TenantCode), ev.Created)
	if err != nil {
		if db.IsNotFound(err) {
			// Customer may arrive before checkout links stripe_customer_id;
			// ask Stripe to retry until metadata or checkout catches up.
			if customer != "" && strings.TrimSpace(sub.Metadata.TenantCode) == "" {
				return errRetry
			}
			return nil
		}
		return err
	}
	subID := strings.TrimSpace(sub.ID)
	// Ignore events for a stale duplicate subscription so cancelling it
	// cannot wipe an active one already linked on the tenant.
	if tenant.StripeSubscriptionID != nil && *tenant.StripeSubscriptionID != "" &&
		subID != "" && subID != *tenant.StripeSubscriptionID {
		return nil
	}
	linked := tenant.StripeSubscriptionID != nil && *tenant.StripeSubscriptionID != ""
	// After delete cleared the link, a late updated must not re-attach the
	// old subscription; only created/checkout may establish a new one.
	if ev.Type == "customer.subscription.updated" && !linked && subID != "" {
		return nil
	}

	plan := tenant.Plan
	// addons stays nil while the event says nothing about the line items, so
	// the tenant keeps the add-ons it has.
	var addons []int64
	syncAddons := false
	inactive := ev.Type == "customer.subscription.deleted" ||
		sub.Status == "canceled" || sub.Status == "unpaid" ||
		sub.Status == "incomplete_expired" || sub.Status == "paused"
	if inactive {
		plan = models.FreePlan
		syncAddons = true
	} else if len(sub.Items.Data) > 0 {
		// One price is the plan; the rest are add-ons, in any order.
		var prices []string
		base := ""
		for _, item := range sub.Items.Data {
			price := strings.TrimSpace(item.Price.ID)
			prices = append(prices, price)
			if mapped := features.PlanForPrice(platform, price); mapped != "" && base == "" {
				base = mapped
			}
		}
		if base != "" {
			plan = base
		}
		found, err := actions.AddonsForPrices(platform, prices)
		if err != nil {
			return err
		}
		for _, addon := range found {
			addons = append(addons, addon.ID)
		}
		syncAddons = true
	} else if mapped := features.NormalizePlan(platform, sub.Metadata.Plan); mapped != models.FreePlan {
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
		return err
	}
	if syncAddons {
		if err := actions.SyncTenantAddons(platform, tenant, addons); err != nil {
			return err
		}
	}
	// ChangePlan keeps prepaid/trial dates when Stripe goes inactive, so a
	// product renewal or operator deadline is not wiped with the subscription.
	return features.ChangePlan(platform, &tenant, plan)
}

var errRetry = errString("retry")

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
			if tenant.StripeCustomerID != nil && *tenant.StripeCustomerID != "" &&
				*tenant.StripeCustomerID != customer {
				return models.Tenant{}, &db.NotFoundError{Table: "tenants"}
			}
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
