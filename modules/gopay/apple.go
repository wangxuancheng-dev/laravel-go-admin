package gopay

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"go.laravel.com/web"

	"app/internal/module"
	"app/modules/payments"
	"plugins/gopay/apple"
)

const appleName = "apple"

var appleProvider = module.PaymentProvider{
	Name:         appleName,
	Capabilities: []string{payments.DirectionCollect, "query"},
	AmountScale:  apple.AmountScale,
	CredentialFields: []module.PaymentCredentialField{
		{Key: "api_secret", Label: "Shared secret", Secret: true, Required: true},
		{Key: "app_id", Label: "Bundle ID"},
		{Key: "sandbox", Label: "Sandbox (true/false)"},
		{Key: "gateway", Label: "Verify URL override"},
	},
	// The App Store charges its product's price; receipts carry no amount.
	CatalogPriced: true,
	Enabled:       func() bool { return true },
	MapCredential: apple.MapCredential,
	Checkout:      appleCheckout,
	Notify:        appleNotify,
	Query:         appleQuery,
}

func appleCheckout(ctx context.Context, req module.PaymentCheckout) (module.PaymentCheckoutResult, error) {
	_ = ctx
	cfg := apple.ApplyParams(apple.DefaultConfig(), req.Params)
	if !cfg.Enabled() {
		return module.PaymentCheckoutResult{}, fmt.Errorf("apple: configure Payments → Credentials")
	}
	// Client pays via StoreKit, then POSTs receipt to /payments/apple/notify.
	return module.PaymentCheckoutResult{
		Kind:        payments.CheckoutParams,
		ProviderRef: "apple-pending-" + strconv.FormatInt(req.ID, 10),
		Params: map[string]string{
			"payment_id": strconv.FormatInt(req.ID, 10),
			"bundle_id":  cfg.BundleID,
			"product_id": req.Params["product_id"],
		},
	}, nil
}

func appleNotify(r *web.Request) (module.PaymentNotifyResult, error) {
	cfg, err := appleConfigForRequest(r)
	if err != nil {
		return module.PaymentNotifyResult{}, err
	}
	values, err := appleNotifyValues(r)
	if err != nil {
		return module.PaymentNotifyResult{}, err
	}
	settleReq, err := apple.ParseSettleNotify(cfg, values)
	if err != nil {
		return module.PaymentNotifyResult{}, err
	}
	settled, err := apple.Settle(r.Context(), cfg, settleReq)
	if err != nil {
		return module.PaymentNotifyResult{}, err
	}
	update := module.PaymentUpdate{
		PaymentID:   settled.PaymentID,
		Provider:    appleName,
		ProviderRef: settled.ProviderRef,
		Status:      settled.Status,
		Metadata:    settled.Raw,
	}
	return module.PaymentNotifyResult{
		Updates:  []module.PaymentUpdate{update},
		Response: web.Text("OK"),
	}, nil
}

func appleQuery(ctx context.Context, req module.PaymentQuery) (module.PaymentQueryResult, error) {
	_ = ctx
	// Receipt verify is settle-only; query reports pending unless metadata already settled.
	status := "pending"
	if strings.HasPrefix(req.ProviderRef, "apple-pending-") {
		status = "pending"
	} else if req.ProviderRef != "" {
		status = "paid"
	}
	return module.PaymentQueryResult{
		ProviderRef: req.ProviderRef,
		Status:      status,
		Raw:         map[string]string{"provider_ref": req.ProviderRef},
	}, nil
}

func appleConfigForRequest(r *web.Request) (apple.Config, error) {
	params, err := payments.ActiveProviderParams(r, appleName)
	if err != nil {
		return apple.Config{}, err
	}
	return apple.ApplyParams(apple.DefaultConfig(), params), nil
}

func appleNotifyValues(r *web.Request) (map[string]string, error) {
	out := map[string]string{}
	if err := r.ParseForm(); err == nil {
		for k, vs := range r.Form {
			if len(vs) > 0 {
				out[k] = vs[0]
			}
		}
	}
	if out["receipt"] != "" && out["payment_id"] != "" {
		return out, nil
	}
	body, err := io.ReadAll(r.Request.Body)
	if err != nil {
		return nil, err
	}
	if len(body) > 0 {
		var payload map[string]any
		if err := json.Unmarshal(body, &payload); err == nil {
			for _, key := range []string{"payment_id", "receipt", "product_id"} {
				if v, ok := payload[key]; ok {
					out[key] = fmt.Sprint(v)
				}
			}
		}
	}
	if out["receipt"] == "" {
		return nil, fmt.Errorf("apple: receipt required")
	}
	return out, nil
}
