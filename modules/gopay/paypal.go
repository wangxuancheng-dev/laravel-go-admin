package gopay

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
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
	Refund:        paypalRefundOrRefuse,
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

// maxNotifyBody bounds a webhook body, which is read before it is verified.
const maxNotifyBody = 1 << 20

// paypalNotify handles a webhook with the credential of the payment it is
// about. PayPal sends every event of an app to the one URL its dashboard
// names, so an order of another workspace is acknowledged and left to that
// workspace's reconcile task, which captures it.
func paypalNotify(r *web.Request) (module.PaymentNotifyResult, error) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxNotifyBody))
	if err != nil {
		return module.PaymentNotifyResult{}, err
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	id, orderID := paypal.NotifiedPayment(body)
	payment, err := model.Find[payments.Payment](r, id)
	if err != nil && !db.IsNotFound(err) {
		return module.PaymentNotifyResult{}, err
	}
	if err != nil || payment.Provider != paypalName ||
		payment.ProviderRef == nil || *payment.ProviderRef != orderID {
		return module.PaymentNotifyResult{Response: web.Text("")}, nil
	}
	cfg, err := paypalConfigFromPayment(r, id)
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
		cfg, err = paypalConfigFromPayment(ctx, req.PaymentID)
		if err != nil {
			return module.PaymentQueryResult{}, err
		}
	}
	result, err := paypal.QueryOrder(ctx, cfg, paypal.QueryRequest{ProviderRef: req.ProviderRef})
	if err == nil && result.Raw["status"] == "APPROVED" {
		// The buyer paid, but the webhook that captures the order never came.
		result, err = paypal.CaptureOrder(ctx, cfg, req.ProviderRef)
	}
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

func paypalRefundOrRefuse(ctx context.Context, req module.PaymentRefund) (module.PaymentRefundResult, error) {
	result, err := paypalRefund(ctx, req)
	return result, module.RefusedUnless(paypal.ErrNoAnswer, err)
}

func paypalRefund(ctx context.Context, req module.PaymentRefund) (module.PaymentRefundResult, error) {
	cfg := paypal.ApplyParams(paypal.DefaultConfig(), req.Metadata)
	if !cfg.Enabled() {
		var err error
		cfg, err = paypalConfigFromPayment(ctx, req.PaymentID)
		if err != nil {
			return module.PaymentRefundResult{}, err
		}
	}
	captureID := strings.TrimSpace(req.Metadata["capture_id"])
	if captureID == "" { // settled by a query rather than a webhook
		order, err := paypal.QueryOrder(ctx, cfg, paypal.QueryRequest{ProviderRef: req.ProviderRef})
		if err != nil {
			return module.PaymentRefundResult{}, err
		}
		captureID = order.CaptureID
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

func paypalConfigFromPayment(ctx context.Context, paymentID int64) (paypal.Config, error) {
	params, err := payments.CredentialParamsForPaymentID(ctx, paymentID, paypalName)
	if err != nil {
		return paypal.Config{}, err
	}
	if len(params) == 0 {
		if params, err = payments.ActiveProviderParams(ctx, paypalName); err != nil {
			return paypal.Config{}, err
		}
	}
	return paypal.ApplyParams(paypal.DefaultConfig(), params), nil
}
