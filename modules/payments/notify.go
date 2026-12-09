package payments

import (
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/internal/metrics"
	"app/internal/module"
)

// Notify is the unified collect callback: /payments/{provider}/notify.
func Notify(r *web.Request) *web.Response {
	return notifyCollect(r, r.PathValue("provider"))
}

// NotifyPayout is the unified payout callback: /payments/{provider}/payout/notify.
func NotifyPayout(r *web.Request) *web.Response {
	return notifyPayout(r, r.PathValue("provider"))
}

// ConfirmPayout answers a channel's payout-confirm check:
// /payments/{provider}/payout/confirm.
func ConfirmPayout(r *web.Request) *web.Response {
	name := r.PathValue("provider")
	provider := module.PaymentProviderNamed(name)
	if provider == nil || provider.PayoutConfirm == nil {
		return web.Abort(http.StatusNotFound)
	}
	result, err := provider.PayoutConfirm(r)
	if err != nil {
		metrics.RecordPaymentWebhook(name, "payout_confirm", false)
		return web.Abort(http.StatusBadRequest)
	}
	metrics.RecordPaymentWebhook(name, "payout_confirm", true)
	if result.Response != nil {
		return result.Response
	}
	return web.Text("OK")
}

// NotifyStripe keeps the historical /stripe/webhook path working for
// dashboards already pointed at it.
func NotifyStripe(r *web.Request) *web.Response {
	return notifyCollect(r, "stripe")
}

func notifyCollect(r *web.Request, name string) *web.Response {
	provider := module.PaymentProviderNamed(name)
	if provider == nil || provider.Notify == nil {
		return web.Abort(http.StatusNotFound)
	}
	result, err := provider.Notify(r)
	if err != nil {
		metrics.RecordPaymentWebhook(name, "collect", false)
		return web.Abort(http.StatusBadRequest)
	}
	res := applyNotify(r, result, false)
	metrics.RecordPaymentWebhook(name, "collect", res.Status < http.StatusBadRequest)
	return res
}

func notifyPayout(r *web.Request, name string) *web.Response {
	provider := module.PaymentProviderNamed(name)
	if provider == nil || provider.PayoutNotify == nil {
		return web.Abort(http.StatusNotFound)
	}
	result, err := provider.PayoutNotify(r)
	if err != nil {
		metrics.RecordPaymentWebhook(name, "payout", false)
		return web.Abort(http.StatusBadRequest)
	}
	res := applyNotify(r, result, true)
	metrics.RecordPaymentWebhook(name, "payout", res.Status < http.StatusBadRequest)
	return res
}

func applyNotify(r *web.Request, result module.PaymentNotifyResult, payout bool) *web.Response {
	// Apply on the request DB: tenant callbacks hit the tenant host (checkout
	// built NotifyURL from r.Root()); Stripe billing uses PLATFORM_HOST.
	for _, update := range result.Updates {
		var err error
		if payout {
			_, err = ApplyPayoutUpdate(r, update)
		} else {
			_, err = ApplyUpdate(r, update)
		}
		if err != nil {
			if db.IsNotFound(err) {
				continue
			}
			return web.Fail(err)
		}
	}
	for _, update := range result.Refunds {
		if _, err := ApplyRefundUpdate(r, update); err != nil && !db.IsNotFound(err) {
			return web.Fail(err)
		}
	}
	if result.Response != nil {
		return result.Response
	}
	if payout {
		return web.Text("SUCCESS")
	}
	return web.JSON(map[string]string{"received": "true"})
}
