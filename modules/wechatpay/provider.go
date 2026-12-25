package wechatpay

import (
	"cmp"
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/model"

	"app/internal/module"
	"app/modules/payments"
	wechatpayplugin "plugins/wechatpay"
)

const providerName = "wechatpay"

var provider = module.PaymentProvider{
	Name:         providerName,
	Capabilities: []string{payments.DirectionCollect, "query", "refund", "reconcile"},
	// Products take yuan; the channel takes fen.
	AmountScale: 100,
	CredentialFields: []module.PaymentCredentialField{
		{Key: "merchant_sn", Label: "Merchant SN", Required: true},
		{Key: "app_id", Label: "App ID", Required: true},
		{Key: "api_secret", Label: "API secret", Secret: true, Required: true},
		{Key: "serial_no", Label: "Certificate serial", Required: true},
		{Key: "private_key", Label: "Merchant private key", Secret: true, Required: true, Multiline: true},
		{Key: "platform_public_key", Label: "Platform public key", Multiline: true},
		{Key: "gateway", Label: "Gateway"},
	},
	// Credentials may live on a product, so the provider is always offered;
	// checkout reports a merchant with nothing configured.
	Enabled:       func() bool { return true },
	MapCredential: mapCredential,
	Checkout:      checkout,
	Notify:        notify,
	Query:         query,
	Refund:        refundOrRefuse,
	Reconcile:     reconcile,
}

// mapCredential turns the credential form's core fields into the plugin's:
// merchant number → mch_id, secret → APIv3 key, gateway → API base. Extras
// (app_id, serial_no, private_key, platform_public_key[_id], …) pass through.
func mapCredential(cfg map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range cfg {
		switch k {
		case "merchant_sn":
			out["mch_id"] = v
		case "api_secret":
			out["api_v3_key"] = v
		case "gateway":
			out["api_base"] = v
		default:
			out[k] = v
		}
	}
	return out
}

func configFromParams(params map[string]string) wechatpayplugin.Config {
	return wechatpayplugin.DefaultConfig().WithParams(params)
}

// checkout reads credential fields from Params (see mapCredential), plus
// pay_method (native, jsapi, h5), openid for JSAPI, callback_url for the
// notification, and description.
func checkout(ctx context.Context, req module.PaymentCheckout) (module.PaymentCheckoutResult, error) {
	if c := strings.TrimSpace(req.Currency); c != "" && !strings.EqualFold(c, "cny") {
		return module.PaymentCheckoutResult{}, fmt.Errorf("wechatpay: only CNY is supported, got %s", c)
	}
	cfg := configFromParams(req.Params)
	sn := wechatpayplugin.OutTradeNo(req.ID, time.Now())
	charge, err := wechatpayplugin.CreateOrder(ctx, cfg, wechatpayplugin.Order{
		OutTradeNo:  sn,
		Description: cmp.Or(req.Params["description"], req.Params["subject"], "Payment "+strconv.FormatInt(req.ID, 10)),
		NotifyURL:   cmp.Or(req.Params["callback_url"], cfg.NotifyURL),
		Amount:      req.Amount,
		Currency:    "CNY",
		Method:      req.Params["pay_method"],
		OpenID:      req.Params["openid"],
		ClientIP:    req.Params["client_ip"],
		ReturnURL:   cmp.Or(req.Params["return_url"], req.SuccessURL),
	})
	if err != nil {
		return module.PaymentCheckoutResult{}, err
	}
	out := module.PaymentCheckoutResult{ProviderRef: sn}
	switch charge.Method {
	case wechatpayplugin.MethodNative:
		out.Kind, out.QRCode = payments.CheckoutQRCode, charge.CodeURL
	case wechatpayplugin.MethodH5:
		out.Kind, out.URL = payments.CheckoutRedirect, charge.H5URL
	default:
		out.Kind, out.Params = payments.CheckoutParams, charge.JSAPI
	}
	return out, nil
}

// refund returns money with the credential the payment was collected on. The
// order total WeChat wants is the payment's own amount, which is in fen.
func refundOrRefuse(ctx context.Context, req module.PaymentRefund) (module.PaymentRefundResult, error) {
	result, err := refund(ctx, req)
	return result, module.RefusedUnless(wechatpayplugin.ErrNoAnswer, err)
}

func refund(ctx context.Context, req module.PaymentRefund) (module.PaymentRefundResult, error) {
	if c := strings.TrimSpace(req.Currency); c != "" && !strings.EqualFold(c, "cny") {
		return module.PaymentRefundResult{}, fmt.Errorf("wechatpay: only CNY is supported, got %s", c)
	}
	if req.ProviderRef == "" {
		return module.PaymentRefundResult{}, fmt.Errorf("wechatpay: order number required")
	}
	params, err := payments.CredentialParamsForPaymentID(ctx, req.PaymentID, providerName)
	if err != nil {
		return module.PaymentRefundResult{}, err
	}
	payment, err := model.Find[payments.Payment](ctx, req.PaymentID)
	if err != nil {
		return module.PaymentRefundResult{}, err
	}
	outRefundNo := wechatpayplugin.RefundNo(req.RefundID, req.ProviderRef)
	res, err := wechatpayplugin.Refund(ctx, configFromParams(params), wechatpayplugin.RefundRequest{
		OutTradeNo:  req.ProviderRef,
		OutRefundNo: outRefundNo,
		Amount:      req.Amount,
		Total:       payment.Amount,
		Currency:    "CNY",
		Reason:      req.Reason,
	})
	if err != nil {
		// The number lets a callback find a refund that got no answer.
		return module.PaymentRefundResult{ProviderRef: outRefundNo}, err
	}
	return module.PaymentRefundResult{
		ProviderRef: cmp.Or(res.OutRefundNo, outRefundNo),
		Status:      res.Status(),
		Raw:         map[string]string{"refund_id": res.RefundID, "status": res.State},
	}, nil
}

func query(ctx context.Context, req module.PaymentQuery) (module.PaymentQueryResult, error) {
	params := req.Params
	if len(params) == 0 && req.PaymentID > 0 {
		var err error
		if params, err = payments.CredentialParamsForPaymentID(ctx, req.PaymentID, providerName); err != nil {
			return module.PaymentQueryResult{}, err
		}
	}
	sn := cmp.Or(req.ProviderRef, req.MerchantSn)
	if sn == "" && req.PaymentID > 0 {
		payment, err := model.Find[payments.Payment](ctx, req.PaymentID)
		if err != nil {
			return module.PaymentQueryResult{}, err
		}
		if payment.ProviderRef != nil {
			sn = *payment.ProviderRef
		}
	}
	if sn == "" {
		return module.PaymentQueryResult{}, fmt.Errorf("wechatpay: order number required")
	}
	tx, err := wechatpayplugin.QueryOrder(ctx, configFromParams(params), sn)
	if err != nil {
		return module.PaymentQueryResult{}, err
	}
	return module.PaymentQueryResult{
		ProviderRef: tx.OutTradeNo,
		Status:      tx.Status(),
		Amount:      tx.Amount.Total,
		Currency:    strings.ToLower(tx.Amount.Currency),
		PaidAmount:  tx.Amount.Total, // PayerTotal leaves out coupons, which WeChat settles to us
		Raw:         map[string]string{"transaction_id": tx.TransactionID, "trade_state": tx.TradeState},
	}, nil
}

// maxStatementDays bounds one statement request: each day is a download.
const maxStatementDays = 31

// reconcile downloads the trade statement for each Beijing-time day from
// req.From to req.To (a lone From is that day). Collects come back as paid
// and refunds as refunded, pending or failed, under our own order and refund
// numbers. Pass Params to select a credential's mapped fields.
func reconcile(ctx context.Context, req module.PaymentReconcile) ([]module.PaymentReconcileItem, error) {
	if c := strings.TrimSpace(req.Currency); c != "" && !strings.EqualFold(c, "cny") {
		return nil, fmt.Errorf("wechatpay: only CNY is supported, got %s", c)
	}
	if req.From.IsZero() {
		return nil, fmt.Errorf("wechatpay: statement needs a start date")
	}
	to := req.To
	if to.IsZero() {
		to = req.From
	}
	if to.Before(req.From) {
		return nil, fmt.Errorf("wechatpay: statement window ends before it starts")
	}
	cfg := configFromParams(req.Params)

	zone := time.FixedZone("CST", 8*3600)
	first := req.From.In(zone)
	day := time.Date(first.Year(), first.Month(), first.Day(), 0, 0, 0, 0, zone)
	last := to.In(zone)
	var items []module.PaymentReconcileItem
	for n := 0; !day.After(last); n++ {
		if n >= maxStatementDays {
			return nil, fmt.Errorf("wechatpay: statement window is longer than %d days", maxStatementDays)
		}
		rows, err := wechatpayplugin.DownloadBill(ctx, cfg, day)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			items = append(items, statementItem(row))
		}
		day = day.AddDate(0, 0, 1)
	}
	return items, nil
}

func statementItem(row wechatpayplugin.BillRow) module.PaymentReconcileItem {
	item := module.PaymentReconcileItem{
		MerchantSn: row.OutTradeNo,
		Fee:        row.Fee,
		Currency:   cmp.Or(strings.ToLower(row.Currency), "cny"),
	}
	if !row.IsRefund() {
		item.Kind, item.ProviderRef, item.Amount = payments.DirectionCollect, row.OutTradeNo, row.Total
		item.Status = payments.StatusPaid
		if row.TradeState != "SUCCESS" {
			item.Status = payments.StatusFailed
		}
		return item
	}
	item.Kind, item.ProviderRef, item.Amount = "refund", row.OutRefundNo, row.RefundAmount
	switch row.RefundState {
	case "SUCCESS":
		item.Status = "refunded"
	case "PROCESSING":
		item.Status = "pending"
	default:
		item.Status = payments.StatusFailed
	}
	return item
}
