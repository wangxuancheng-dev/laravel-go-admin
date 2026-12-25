package gopay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"time"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/internal/module"
	"app/internal/tenancy"
	"app/modules/payments"
	"plugins/gopay/apple"
)

const appleName = "apple"

var appleProvider = module.PaymentProvider{
	Name:         appleName,
	Capabilities: []string{payments.DirectionCollect},
	AmountScale:  apple.AmountScale,
	CredentialFields: []module.PaymentCredentialField{
		{Key: "api_secret", Label: "Shared secret", Secret: true, Required: true},
		{Key: "app_id", Label: "Bundle ID", Required: true},
		{Key: "sandbox", Label: "Sandbox (true/false)"},
		{Key: "gateway", Label: "Verify URL override"},
	},
	// The App Store charges its product's price; receipts carry no amount.
	CatalogPriced: true,
	Enabled:       func() bool { return true },
	MapCredential: apple.MapCredential,
	Checkout:      appleCheckout,
	Notify:        appleNotify,
}

func appleCheckout(ctx context.Context, req module.PaymentCheckout) (module.PaymentCheckoutResult, error) {
	cfg := apple.ApplyParams(apple.DefaultConfig(), req.Params)
	if !cfg.Enabled() {
		return module.PaymentCheckoutResult{}, fmt.Errorf("apple: configure Payments → Credentials")
	}
	if req.Params["product_id"] == "" {
		return module.PaymentCheckoutResult{}, errNoProduct
	}
	// Client pays via StoreKit, then POSTs receipt to /payments/apple/notify.
	// The reference is the App Store transaction, known only then.
	return module.PaymentCheckoutResult{
		Kind: payments.CheckoutParams,
		Params: map[string]string{
			"payment_id": strconv.FormatInt(req.ID, 10),
			"bundle_id":  cfg.BundleID,
			"product_id": req.Params["product_id"],
		},
	}, nil
}

// errNoProduct: receipts carry no amount, so the App Store product is all that
// ties a purchase to what the payment is for.
var errNoProduct = errors.New("apple: set product_id (the App Store product) in the payment product's params")

// appleNotify settles a payment with the receipt its buyer posts. Nothing
// about the caller is trusted: a refused receipt changes nothing, and the
// product comes from the payment, not the form.
func appleNotify(r *web.Request) (module.PaymentNotifyResult, error) {
	values, err := appleNotifyValues(r)
	if err != nil {
		return module.PaymentNotifyResult{}, err
	}
	req, err := apple.ParseSettleNotify(apple.Config{}, values)
	if err != nil {
		return module.PaymentNotifyResult{}, err
	}
	params, err := payments.CredentialParamsForPaymentID(r, req.PaymentID, appleName)
	if err != nil {
		return module.PaymentNotifyResult{}, err
	}
	if req.ProductID = params["product_id"]; req.ProductID == "" {
		return module.PaymentNotifyResult{}, errNoProduct
	}
	settled, err := apple.Settle(r.Context(), apple.ApplyParams(apple.DefaultConfig(), params), req)
	if err != nil {
		return module.PaymentNotifyResult{}, err
	}
	if settled.Status != payments.StatusPaid {
		return module.PaymentNotifyResult{}, fmt.Errorf("apple: receipt refused with status %s", settled.Raw["status"])
	}
	transaction, err := claimTransaction(r, settled)
	if err != nil {
		return module.PaymentNotifyResult{}, err
	}
	return module.PaymentNotifyResult{
		Updates: []module.PaymentUpdate{{
			PaymentID:   settled.PaymentID,
			Provider:    appleName,
			ProviderRef: transaction,
			Status:      settled.Status,
			Metadata:    settled.Raw,
		}},
		Response: web.Text("OK"),
	}, nil
}

// claimTransaction picks the receipt's purchase that pays for this payment:
// the one it already has, else one no other payment used. The short claim in
// the cache keeps two payments posted at once from taking the same one.
// shortcut: workspaces selling through one shared Apple app don't see each
// other's payments, give each its own bundle ID until claims are kept platform-wide.
func claimTransaction(ctx context.Context, settled apple.SettleResult) (string, error) {
	payment, err := model.Find[payments.Payment](ctx, settled.PaymentID)
	if err != nil {
		return "", err
	}
	if payment.ProviderRef != nil && slices.Contains(settled.Transactions, *payment.ProviderRef) {
		return *payment.ProviderRef, nil
	}
	for _, transaction := range settled.Transactions {
		key := "apple:transaction:" + transaction
		if _, err := tenancy.Cache(ctx).Add(ctx, key, settled.PaymentID, time.Minute); err != nil {
			return "", err
		}
		owner, _, err := tenancy.Cache(ctx).Get[int64](ctx, key)
		if err != nil {
			return "", err
		}
		if owner != settled.PaymentID {
			continue
		}
		used, err := model.Query[payments.Payment]().Where("provider", "=", appleName).
			Where("provider_ref", "=", transaction).Where("id", "!=", settled.PaymentID).Exists(ctx)
		if err != nil {
			return "", err
		}
		if !used {
			return transaction, nil
		}
	}
	return "", errors.New("apple: the receipt's purchases already paid for other payments")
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
			for _, key := range []string{"payment_id", "receipt"} {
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
