package payagg

import (
	"context"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/internal/module"
	"app/modules/payments"
	payaggplugin "plugins/payagg"
	"plugins/payagg/justpay"
	"plugins/payagg/ocean"
)

// justpayCredentialFields is the admin form for Ocean / JustPay-style drivers.
var justpayCredentialFields = []module.PaymentCredentialField{
	{Key: "merchant_sn", Label: "Merchant SN", Required: true},
	{Key: "api_secret", Label: "API secret", Secret: true, Required: true},
	{Key: "gateway", Label: "Gateway"},
}

// adapt wraps a portable Driver as this app's PaymentProvider.
func adapt(d payaggplugin.Driver) module.PaymentProvider {
	p := module.PaymentProvider{
		Name:             d.Name(),
		Capabilities:     append([]string{}, d.Capabilities()...),
		AmountScale:      d.AmountScale(),
		CredentialFields: append([]module.PaymentCredentialField{}, justpayCredentialFields...),
		Enabled:          func() bool { return true },
		MapCredential:    d.MapCredential,
		Checkout:         adaptCollect(d),
		Notify:           adaptCollectNotify(d),
		Query:            adaptQueryCollect(d),
		Payout:           adaptPayout(d),
		PayoutNotify:     adaptPayoutNotify(d),
		PayoutQuery:      adaptQueryPayout(d),
		Balance:          adaptBalance(d),
		PayoutConfirm:    adaptPayoutConfirm(d),
	}
	if payaggplugin.Supports(d, "refund") {
		p.Refund = adaptRefund(d)
	}
	if payaggplugin.Supports(d, "reconcile") {
		p.Reconcile = adaptReconcile(d)
	}
	return p
}

func adaptRefund(d payaggplugin.Driver) func(context.Context, module.PaymentRefund) (module.PaymentRefundResult, error) {
	return func(ctx context.Context, req module.PaymentRefund) (module.PaymentRefundResult, error) {
		cfg, err := resolveConfig(ctx, d, req.PaymentID, false, req.ProviderRef)
		if err != nil {
			return module.PaymentRefundResult{}, err
		}
		result, err := d.Refund(ctx, cfg, payaggplugin.RefundRequest{
			PaymentID: req.PaymentID, RefundID: req.RefundID, ProviderRef: req.ProviderRef,
			Amount: req.Amount, Currency: req.Currency, Reason: req.Reason,
		})
		if err != nil {
			return module.PaymentRefundResult{}, err
		}
		return module.PaymentRefundResult{ProviderRef: result.ProviderRef, Status: result.Status, Raw: result.Raw}, nil
	}
}

func adaptReconcile(d payaggplugin.Driver) func(context.Context, module.PaymentReconcile) ([]module.PaymentReconcileItem, error) {
	return func(ctx context.Context, req module.PaymentReconcile) ([]module.PaymentReconcileItem, error) {
		cfg := d.ApplyParams(baseConfig(d), req.Params)
		rows, err := d.Reconcile(ctx, cfg, payaggplugin.ReconcileRequest{
			From: req.From, To: req.To, Currency: req.Currency, Params: req.Params,
		})
		if err != nil {
			return nil, err
		}
		out := make([]module.PaymentReconcileItem, 0, len(rows))
		for _, row := range rows {
			out = append(out, module.PaymentReconcileItem(row))
		}
		return out, nil
	}
}

func adaptCollect(d payaggplugin.Driver) func(context.Context, module.PaymentCheckout) (module.PaymentCheckoutResult, error) {
	return func(ctx context.Context, req module.PaymentCheckout) (module.PaymentCheckoutResult, error) {
		cfg := d.ApplyParams(baseConfig(d), req.Params)
		params := cloneParams(req.Params)
		if req.SuccessURL != "" {
			params["success_url"] = req.SuccessURL
			if params["return_url"] == "" {
				params["return_url"] = req.SuccessURL
			}
		}
		result, err := d.Collect(ctx, cfg, payaggplugin.CollectRequest{
			ID: req.ID, Amount: req.Amount, Currency: req.Currency, Params: params,
		})
		if err != nil {
			return module.PaymentCheckoutResult{}, err
		}
		out := module.PaymentCheckoutResult{
			ProviderRef: result.ProviderRef,
			URL:         result.URL,
			QRCode:      result.QRCode,
			Params:      result.Raw,
		}
		switch result.Kind {
		case "redirect":
			out.Kind = payments.CheckoutRedirect
		case "qrcode":
			out.Kind = payments.CheckoutQRCode
		default:
			out.Kind = payments.CheckoutParams
		}
		return out, nil
	}
}

func adaptCollectNotify(d payaggplugin.Driver) func(*web.Request) (module.PaymentNotifyResult, error) {
	return func(r *web.Request) (module.PaymentNotifyResult, error) {
		cfg, err := configForNotify(r, d, false)
		if err != nil {
			return module.PaymentNotifyResult{}, err
		}
		parsed, err := d.ParseCollectNotify(r.Request, cfg)
		if err != nil {
			return module.PaymentNotifyResult{}, err
		}
		return toNotifyResult(d.Name(), parsed), nil
	}
}

func adaptQueryCollect(d payaggplugin.Driver) func(context.Context, module.PaymentQuery) (module.PaymentQueryResult, error) {
	return func(ctx context.Context, req module.PaymentQuery) (module.PaymentQueryResult, error) {
		cfg, err := configForQuery(ctx, d, req, false)
		if err != nil {
			return module.PaymentQueryResult{}, err
		}
		result, err := d.QueryCollect(ctx, cfg, payaggplugin.QueryRequest{
			PaymentID: req.PaymentID, ProviderRef: req.ProviderRef,
			MerchantSn: req.MerchantSn, Params: req.Params,
		})
		if err != nil {
			return module.PaymentQueryResult{}, err
		}
		return toQueryResult(result), nil
	}
}

func adaptPayout(d payaggplugin.Driver) func(context.Context, module.PaymentPayout) (module.PaymentPayoutResult, error) {
	return func(ctx context.Context, req module.PaymentPayout) (module.PaymentPayoutResult, error) {
		cfg := d.ApplyParams(baseConfig(d), req.Params)
		result, err := d.Payout(ctx, cfg, payaggplugin.PayoutRequest{
			ID: req.ID, Amount: req.Amount, Currency: req.Currency,
			CallbackURL: req.CallbackURL, Params: req.Params,
		})
		if err != nil {
			return module.PaymentPayoutResult{}, err
		}
		return module.PaymentPayoutResult{ProviderRef: result.ProviderRef, Raw: result.Raw}, nil
	}
}

func adaptPayoutNotify(d payaggplugin.Driver) func(*web.Request) (module.PaymentNotifyResult, error) {
	return func(r *web.Request) (module.PaymentNotifyResult, error) {
		cfg, err := configForNotify(r, d, true)
		if err != nil {
			return module.PaymentNotifyResult{}, err
		}
		parsed, err := d.ParsePayoutNotify(r.Request, cfg)
		if err != nil {
			return module.PaymentNotifyResult{}, err
		}
		return toNotifyResult(d.Name(), parsed), nil
	}
}

func adaptQueryPayout(d payaggplugin.Driver) func(context.Context, module.PaymentQuery) (module.PaymentQueryResult, error) {
	return func(ctx context.Context, req module.PaymentQuery) (module.PaymentQueryResult, error) {
		cfg, err := configForQuery(ctx, d, req, true)
		if err != nil {
			return module.PaymentQueryResult{}, err
		}
		result, err := d.QueryPayout(ctx, cfg, payaggplugin.QueryRequest{
			PaymentID: req.PaymentID, ProviderRef: req.ProviderRef,
			MerchantSn: req.MerchantSn, Params: req.Params,
		})
		if err != nil {
			return module.PaymentQueryResult{}, err
		}
		return toQueryResult(result), nil
	}
}

func adaptBalance(d payaggplugin.Driver) func(context.Context) ([]module.PaymentBalance, error) {
	return func(ctx context.Context) ([]module.PaymentBalance, error) {
		rows, err := d.Balance(ctx, baseConfig(d))
		if err != nil {
			return nil, err
		}
		out := make([]module.PaymentBalance, 0, len(rows))
		for _, row := range rows {
			out = append(out, module.PaymentBalance{
				Currency:          row.Currency,
				AvailableAmount:   row.AvailableAmount,
				UnsettledAmount:   row.UnsettledAmount,
				UnavailableAmount: row.UnavailableAmount,
			})
		}
		return out, nil
	}
}

func adaptPayoutConfirm(d payaggplugin.Driver) func(*web.Request) (module.PaymentNotifyResult, error) {
	return func(r *web.Request) (module.PaymentNotifyResult, error) {
		deny := module.PaymentNotifyResult{Response: web.Text("DENY")}
		cfg, err := configForNotify(r, d, true)
		if err != nil {
			return module.PaymentNotifyResult{}, err
		}
		parsed, err := d.ParsePayoutConfirm(r.Request, cfg)
		if err != nil {
			return deny, nil
		}
		if parsed.RecordID == 0 {
			return deny, nil
		}
		payout, err := model.Find[payments.Payout](r, parsed.RecordID)
		if err != nil {
			if db.IsNotFound(err) {
				return deny, nil
			}
			return module.PaymentNotifyResult{}, err
		}
		if payout.Provider != d.Name() {
			return deny, nil
		}
		if parsed.Amount > 0 && payout.Amount != parsed.Amount {
			return deny, nil
		}
		return module.PaymentNotifyResult{Response: web.Text("OK")}, nil
	}
}

func configForNotify(r *web.Request, d payaggplugin.Driver, payout bool) (payaggplugin.Config, error) {
	if err := r.ParseForm(); err != nil {
		return payaggplugin.Config{}, err
	}
	params := payaggplugin.FormValues(r.PostForm)
	var recordID int64
	var providerRef string
	if payout {
		recordID = parsePrefixedID(params["merchantPaymentSn"], "O")
		providerRef = params["paymentSn"]
	} else {
		recordID = parsePrefixedID(params["merchantTradeSn"], "P")
		providerRef = params["tradeSn"]
	}
	return resolveConfig(r, d, recordID, payout, providerRef)
}

func configForQuery(ctx context.Context, d payaggplugin.Driver, req module.PaymentQuery, payout bool) (payaggplugin.Config, error) {
	cfg := baseConfig(d)
	if len(req.Params) > 0 {
		cfg = d.ApplyParams(cfg, req.Params)
		if cfg.Enabled() {
			return cfg, nil
		}
	}
	return resolveConfig(ctx, d, req.PaymentID, payout, req.ProviderRef)
}

func resolveConfig(ctx context.Context, d payaggplugin.Driver, recordID int64, payout bool, providerRef string) (payaggplugin.Config, error) {
	cfg := baseConfig(d)
	var params map[string]string
	var err error
	name := d.Name()
	if recordID > 0 {
		if payout {
			params, err = payments.CredentialParamsForPayoutID(ctx, recordID, name)
		} else {
			params, err = payments.CredentialParamsForPaymentID(ctx, recordID, name)
		}
	} else if providerRef != "" {
		params, err = paramsByProviderRef(ctx, name, providerRef, payout)
	}
	if err != nil {
		return cfg, err
	}
	if len(params) > 0 {
		cfg = d.ApplyParams(cfg, params)
	}
	return cfg, nil
}

func paramsByProviderRef(ctx context.Context, provider, providerRef string, payout bool) (map[string]string, error) {
	if payout {
		row, err := model.Query[payments.Payout]().
			Where("provider", "=", provider).
			Where("provider_ref", "=", providerRef).
			First(ctx)
		if err != nil {
			if db.IsNotFound(err) {
				return nil, nil
			}
			return nil, err
		}
		return payments.ProviderParamsForRecord(ctx, provider, row.Metadata)
	}
	row, err := model.Query[payments.Payment]().
		Where("provider", "=", provider).
		Where("provider_ref", "=", providerRef).
		First(ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return payments.ProviderParamsForRecord(ctx, provider, row.Metadata)
}

func baseConfig(d payaggplugin.Driver) payaggplugin.Config {
	switch d.Name() {
	case "ocean":
		return ocean.FromEnv()
	case "justpay":
		return justpay.FromEnv()
	}
	return payaggplugin.Config{}
}

func toNotifyResult(provider string, parsed payaggplugin.NotifyResult) module.PaymentNotifyResult {
	updates := make([]module.PaymentUpdate, 0, len(parsed.Updates))
	for _, u := range parsed.Updates {
		updates = append(updates, module.PaymentUpdate{
			PaymentID: u.PaymentID, Provider: provider, ProviderRef: u.ProviderRef,
			Status: u.Status, PaidAmount: u.PaidAmount, Metadata: u.Metadata,
		})
	}
	body := parsed.ResponseBody
	if body == "" {
		body = "SUCCESS"
	}
	return module.PaymentNotifyResult{Updates: updates, Response: web.Text(body)}
}

func toQueryResult(result payaggplugin.QueryResult) module.PaymentQueryResult {
	return module.PaymentQueryResult{
		ProviderRef: result.ProviderRef,
		Status:      result.Status,
		Amount:      result.Amount,
		Currency:    result.Currency,
		PaidAmount:  result.PaidAmount,
		Fee:         result.Fee,
		Raw:         result.Raw,
	}
}

func cloneParams(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func parsePrefixedID(sn, prefix string) int64 {
	if !strings.HasPrefix(sn, prefix) {
		return 0
	}
	id, _ := strconv.ParseInt(strings.TrimPrefix(sn, prefix), 10, 64)
	return id
}
