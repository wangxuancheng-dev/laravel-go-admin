package alipay

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/lang"

	"go.laravel.com/model"

	alipayplugin "plugins/alipay"

	"app/internal/i18n"
	"app/internal/module"
	"app/modules/payments"
	"app/modules/settings"
)

const providerName = "alipay"

var provider = module.PaymentProvider{
	Name:         providerName,
	Capabilities: []string{payments.DirectionCollect, "query", "refund", "reconcile"},
	// Products take yuan; the channel amounts are fen on our side.
	AmountScale: 100,
	CredentialFields: []module.PaymentCredentialField{
		{Key: "app_id", Label: "App ID", Required: true},
		{Key: "private_key", Label: "App private key", Secret: true, Required: true, Multiline: true},
		{Key: "platform_public_key", Label: "Alipay public key", Required: true, Multiline: true},
		{Key: "gateway", Label: "Gateway"},
		{Key: "seller_id", Label: "Seller ID"},
	},
	// Credentials may live on a product, so the provider is always offered;
	// checkout reports an app with nothing configured.
	Enabled:       func() bool { return true },
	MapCredential: mapCredential,
	Checkout:      checkout,
	Notify:        notify,
	Query:         query,
	Refund:        refundOrRefuse,
	Reconcile:     reconcile,
}

// mapCredential keeps unified storage keys and adds legacy aliases the plugin
// still reads (merchant_sn / api_secret / alipay_public_key).
func mapCredential(cfg map[string]string) map[string]string {
	out := map[string]string{}
	maps.Copy(out, cfg)
	if v := strings.TrimSpace(cfg["app_id"]); v != "" {
		out["app_id"] = v
		if strings.TrimSpace(out["merchant_sn"]) == "" {
			out["merchant_sn"] = v
		}
	} else if v := strings.TrimSpace(cfg["merchant_sn"]); v != "" {
		out["app_id"] = v
	}
	if v := strings.TrimSpace(cfg["private_key"]); v != "" {
		out["private_key"] = v
		if strings.TrimSpace(out["api_secret"]) == "" {
			out["api_secret"] = v
		}
	} else if v := strings.TrimSpace(cfg["api_secret"]); v != "" {
		out["private_key"] = v
	}
	if v := strings.TrimSpace(cfg["platform_public_key"]); v != "" {
		out["platform_public_key"] = v
		out["alipay_public_key"] = v
	} else if v := strings.TrimSpace(cfg["alipay_public_key"]); v != "" {
		out["platform_public_key"] = v
		out["alipay_public_key"] = v
	}
	return out
}

func configFromParams(params map[string]string) alipayplugin.Config {
	return alipayplugin.DefaultConfig().WithParams(params)
}

// checkout reads credential fields from Params (see mapCredential), plus
// pay_method (page, wap, qr), callback_url for the notification, return_url
// and subject.
func checkout(ctx context.Context, req module.PaymentCheckout) (module.PaymentCheckoutResult, error) {
	if c := strings.TrimSpace(req.Currency); c != "" && !strings.EqualFold(c, "cny") {
		return module.PaymentCheckoutResult{}, fmt.Errorf("alipay: only CNY is supported, got %s", c)
	}
	cfg := configFromParams(req.Params)
	sn := alipayplugin.OutTradeNo(req.ID, time.Now())
	charge, err := alipayplugin.CreateTrade(ctx, cfg, alipayplugin.Trade{
		OutTradeNo: sn,
		Subject:    cmp.Or(req.Params["subject"], req.Params["description"], lang.Get(i18n.WithLocale(ctx, settings.DefaultLocale(ctx)), "Payment :id", "id", strconv.FormatInt(req.ID, 10))),
		Amount:     req.Amount,
		NotifyURL:  cmp.Or(req.Params["callback_url"], cfg.NotifyURL),
		ReturnURL:  cmp.Or(req.Params["return_url"], req.SuccessURL, cfg.ReturnURL),
		Method:     req.Params["pay_method"],
	})
	if err != nil {
		return module.PaymentCheckoutResult{}, err
	}
	if charge.Method == alipayplugin.MethodQR {
		return module.PaymentCheckoutResult{Kind: payments.CheckoutQRCode, QRCode: charge.QRCode, ProviderRef: sn}, nil
	}
	return module.PaymentCheckoutResult{Kind: payments.CheckoutRedirect, URL: charge.URL, ProviderRef: sn}, nil
}

// refund returns money with the credential the payment was collected on.
func refundOrRefuse(ctx context.Context, req module.PaymentRefund) (module.PaymentRefundResult, error) {
	result, err := refund(ctx, req)
	return result, module.RefusedUnless(alipayplugin.ErrNoAnswer, err)
}

func refund(ctx context.Context, req module.PaymentRefund) (module.PaymentRefundResult, error) {
	if c := strings.TrimSpace(req.Currency); c != "" && !strings.EqualFold(c, "cny") {
		return module.PaymentRefundResult{}, fmt.Errorf("alipay: only CNY is supported, got %s", c)
	}
	if req.ProviderRef == "" {
		return module.PaymentRefundResult{}, fmt.Errorf("alipay: order number required")
	}
	params, err := payments.CredentialParamsForPaymentID(ctx, req.PaymentID, providerName)
	if err != nil {
		return module.PaymentRefundResult{}, err
	}
	res, err := alipayplugin.Refund(ctx, configFromParams(params), alipayplugin.RefundRequest{
		OutTradeNo:   req.ProviderRef,
		OutRequestNo: alipayplugin.RefundNo(req.RefundID, req.ProviderRef),
		Amount:       req.Amount,
		Reason:       req.Reason,
	})
	if err != nil {
		// The number lets a callback find a refund that got no answer.
		return module.PaymentRefundResult{ProviderRef: alipayplugin.RefundNo(req.RefundID, req.ProviderRef)}, err
	}
	return module.PaymentRefundResult{
		ProviderRef: alipayplugin.RefundNo(req.RefundID, req.ProviderRef),
		Status:      res.Status(),
		Raw:         map[string]string{"trade_no": res.TradeNo, "fund_change": res.FundChange},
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
		return module.PaymentQueryResult{}, fmt.Errorf("alipay: order number required")
	}
	tx, err := alipayplugin.QueryTrade(ctx, configFromParams(params), sn)
	if err != nil {
		return module.PaymentQueryResult{}, err
	}
	fen, err := tx.AmountFen()
	if err != nil {
		return module.PaymentQueryResult{}, err
	}
	return module.PaymentQueryResult{
		ProviderRef: tx.OutTradeNo,
		Status:      tx.Status(),
		Amount:      fen,
		Currency:    "cny",
		PaidAmount:  fen,
		Raw:         map[string]string{"trade_no": tx.TradeNo, "trade_status": tx.TradeStatus},
	}, nil
}

// maxStatementDays bounds one statement request: each day is a download.
const maxStatementDays = 31

// reconcile downloads the business statement for each Beijing-time day from
// req.From to req.To (a lone From is that day). Trades come back as paid and
// refunds as refunded, under our own order and refund request numbers. Pass
// Params to select a credential's mapped fields.
func reconcile(ctx context.Context, req module.PaymentReconcile) ([]module.PaymentReconcileItem, error) {
	if c := strings.TrimSpace(req.Currency); c != "" && !strings.EqualFold(c, "cny") {
		return nil, fmt.Errorf("alipay: only CNY is supported, got %s", c)
	}
	if req.From.IsZero() {
		return nil, fmt.Errorf("alipay: statement needs a start date")
	}
	to := req.To
	if to.IsZero() {
		to = req.From
	}
	if to.Before(req.From) {
		return nil, fmt.Errorf("alipay: statement window ends before it starts")
	}
	cfg := configFromParams(req.Params)

	zone := time.FixedZone("CST", 8*3600)
	first := req.From.In(zone)
	day := time.Date(first.Year(), first.Month(), first.Day(), 0, 0, 0, 0, zone)
	last := to.In(zone)
	var items []module.PaymentReconcileItem
	for n := 0; !day.After(last); n++ {
		if n >= maxStatementDays {
			return nil, fmt.Errorf("alipay: statement window is longer than %d days", maxStatementDays)
		}
		rows, err := alipayplugin.DownloadBill(ctx, cfg, day)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			switch {
			case row.IsTrade():
				items = append(items, module.PaymentReconcileItem{
					Kind: payments.DirectionCollect, ProviderRef: row.OutTradeNo, MerchantSn: row.OutTradeNo,
					Status: payments.StatusPaid, Amount: row.Amount, Fee: row.Fee, Currency: "cny",
				})
			case row.IsRefund():
				items = append(items, module.PaymentReconcileItem{
					Kind: "refund", ProviderRef: cmp.Or(row.RefundNo, row.TradeNo), MerchantSn: row.OutTradeNo,
					Status: "refunded", Amount: abs(row.Amount), Fee: row.Fee, Currency: "cny",
				})
			}
		}
		day = day.AddDate(0, 0, 1)
	}
	return items, nil
}

func abs(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}
