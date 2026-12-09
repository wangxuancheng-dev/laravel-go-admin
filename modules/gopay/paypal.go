package gopay

import (
	"cmp"
	"context"
	"fmt"
	"strconv"
	"strings"

	"go.laravel.com/web"

	"app/internal/module"
	"app/modules/payments"
	"plugins/gopay/paypal"
)

const paypalName = "paypal"

var paypalProvider = module.PaymentProvider{
	Name:         paypalName,
	Capabilities: []string{payments.DirectionCollect, "query", "refund"},
	AmountScale:  paypal.AmountScale,
	CredentialFields: []module.PaymentCredentialField{
		{Key: "client_id", Label: "Client ID", Required: true},
		{Key: "api_secret", Label: "Secret", Secret: true, Required: true},
		{Key: "webhook_id", Label: "Webhook ID", Required: true},
		{Key: "sandbox", Label: "Sandbox (true/false)"},
		{Key: "gateway", Label: "API base override"},
	},
	Enabled:       func() bool { return true },
	MapCredential: paypal.MapCredential,
	Checkout:      paypalCheckout,
	Notify:        paypalNotify,
	Query:         paypalQuery,
	Refund:        paypalRefund,
}

func paypalCheckout(ctx context.Context, req module.PaymentCheckout) (module.PaymentCheckoutResult, error) {
	cfg := paypal.ApplyParams(paypal.DefaultConfig(), req.Params)
	if !cfg.Enabled() {
		return module.PaymentCheckoutResult{}, fmt.Errorf("paypal: configure Payments → Credentials")
	}
	result, err := paypal.Collect(ctx, cfg, paypal.CollectRequest{
		ID:          req.ID,
		Amount:      req.Amount,
		Currency:    req.Currency,
		SuccessURL:  cmp.Or(req.Params["return_url"], req.SuccessURL),
		CancelURL:   cmp.Or(req.Params["cancel_url"], req.CancelURL),
		Description: cmp.Or(req.Params["description"], req.Params["subject"], "Payment "+strconv.FormatInt(req.ID, 10)),
		BrandName:   req.Params["brand_name"],
	})
	if err != nil {
		return module.PaymentCheckoutResult{}, err
	}
	return module.PaymentCheckoutResult{
		Kind:        payments.CheckoutRedirect,
		URL:         result.URL,
		ProviderRef: result.ProviderRef,
		Params:      result.Raw,
	}, nil
}

func paypalNotify(r *web.Request) (module.PaymentNotifyResult, error) {
	cfg, err := paypalConfigForRequest(r)
	if err != nil {
		return module.PaymentNotifyResult{}, err
	}
	parsed, err := paypal.ParseNotify(r.Context(), cfg, r.Request)
	if err != nil {
		return module.PaymentNotifyResult{}, err
	}
	updates := make([]module.PaymentUpdate, 0, len(parsed.Updates))
	for _, u := range parsed.Updates {
		meta := u.Metadata
		if meta == nil {
			meta = map[string]string{}
		}
		if u.CaptureID != "" {
			meta["capture_id"] = u.CaptureID
		}
		updates = append(updates, module.PaymentUpdate{
			PaymentID:   u.PaymentID,
			Provider:    paypalName,
			ProviderRef: u.ProviderRef,
			Status:      u.Status,
			PaidAmount:  u.PaidAmount,
			Metadata:    meta,
		})
	}
	return module.PaymentNotifyResult{
		Updates:  updates,
		Response: web.Text(""),
	}, nil
}

func paypalQuery(ctx context.Context, req module.PaymentQuery) (module.PaymentQueryResult, error) {
	cfg := paypal.ApplyParams(paypal.DefaultConfig(), req.Params)
	if !cfg.Enabled() {
		var err error
		cfg, err = paypalConfigFromPayment(ctx, req.PaymentID, req.ProviderRef)
		if err != nil {
			return module.PaymentQueryResult{}, err
		}
	}
	result, err := paypal.QueryOrder(ctx, cfg, paypal.QueryRequest{ProviderRef: req.ProviderRef})
	if err != nil {
		return module.PaymentQueryResult{}, err
	}
	return module.PaymentQueryResult{
		ProviderRef: result.ProviderRef,
		Status:      result.Status,
		Amount:      result.Amount,
		Currency:    result.Currency,
		PaidAmount:  result.PaidAmount,
		Raw:         result.Raw,
	}, nil
}

func paypalRefund(ctx context.Context, req module.PaymentRefund) (module.PaymentRefundResult, error) {
	cfg := paypal.ApplyParams(paypal.DefaultConfig(), req.Metadata)
	if !cfg.Enabled() {
		var err error
		cfg, err = paypalConfigFromPayment(ctx, req.PaymentID, req.ProviderRef)
		if err != nil {
			return module.PaymentRefundResult{}, err
		}
	}
	captureID := strings.TrimSpace(req.Metadata["capture_id"])
	if captureID == "" {
		return module.PaymentRefundResult{}, fmt.Errorf("paypal: capture_id required in payment metadata")
	}
	result, err := paypal.RefundCapture(ctx, cfg, paypal.RefundRequest{
		CaptureID: captureID,
		RefundID:  req.RefundID,
		Amount:    req.Amount,
		Currency:  req.Currency,
		Reason:    req.Reason,
	})
	if err != nil {
		return module.PaymentRefundResult{}, err
	}
	return module.PaymentRefundResult{
		ProviderRef: result.ProviderRef,
		Status:      result.Status,
		Raw:         result.Raw,
	}, nil
}

func paypalConfigForRequest(r *web.Request) (paypal.Config, error) {
	params, err := payments.ActiveProviderParams(r, paypalName)
	if err != nil {
		return paypal.Config{}, err
	}
	return paypal.ApplyParams(paypal.DefaultConfig(), params), nil
}

func paypalConfigFromPayment(ctx context.Context, paymentID int64, providerRef string) (paypal.Config, error) {
	var params map[string]string
	var err error
	if paymentID > 0 {
		params, err = payments.CredentialParamsForPaymentID(ctx, paymentID, paypalName)
	} else {
		params, err = payments.ActiveProviderParams(ctx, paypalName)
	}
	if err != nil {
		return paypal.Config{}, err
	}
	_ = providerRef
	return paypal.ApplyParams(paypal.DefaultConfig(), params), nil
}
