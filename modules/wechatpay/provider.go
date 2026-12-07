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
	Capabilities: []string{payments.DirectionCollect, "query", "refund"},
	// Products take yuan; the channel takes fen.
	AmountScale: 100,
	// Credentials may live on a product, so the provider is always offered;
	// checkout reports a merchant with nothing configured.
	Enabled:       func() bool { return true },
	MapCredential: mapCredential,
	Checkout:      checkout,
	Notify:        notify,
	Query:         query,
	Refund:        refund,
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

func envConfig(params map[string]string) wechatpayplugin.Config {
	return wechatpayplugin.FromEnv().WithParams(params)
}

// checkout reads credential fields from Params (see mapCredential), plus
// pay_method (native, jsapi, h5), openid for JSAPI, callback_url for the
// notification, and description.
func checkout(ctx context.Context, req module.PaymentCheckout) (module.PaymentCheckoutResult, error) {
	if c := strings.TrimSpace(req.Currency); c != "" && !strings.EqualFold(c, "cny") {
		return module.PaymentCheckoutResult{}, fmt.Errorf("wechatpay: only CNY is supported, got %s", c)
	}
	cfg := envConfig(req.Params)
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
	res, err := wechatpayplugin.Refund(ctx, envConfig(params), wechatpayplugin.RefundRequest{
		OutTradeNo:  req.ProviderRef,
		OutRefundNo: outRefundNo,
		Amount:      req.Amount,
		Total:       payment.Amount,
		Currency:    "CNY",
		Reason:      req.Reason,
	})
	if err != nil {
		return module.PaymentRefundResult{}, err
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
	tx, err := wechatpayplugin.QueryOrder(ctx, envConfig(params), sn)
	if err != nil {
		return module.PaymentQueryResult{}, err
	}
	return module.PaymentQueryResult{
		ProviderRef: tx.OutTradeNo,
		Status:      tx.Status(),
		Amount:      tx.Amount.Total,
		Currency:    strings.ToLower(tx.Amount.Currency),
		PaidAmount:  tx.Amount.PayerTotal,
		Raw:         map[string]string{"transaction_id": tx.TransactionID, "trade_state": tx.TradeState},
	}, nil
}
