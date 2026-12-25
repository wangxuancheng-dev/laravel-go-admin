package ocean

import (
	"context"
	"errors"
	"fmt"
	"maps"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/internal/module"
	"app/modules/payments"
	oceanplugin "plugins/ocean"
)

const providerName = "ocean"

var provider = module.PaymentProvider{
	Name:         providerName,
	Capabilities: []string{payments.DirectionCollect, payments.DirectionPayout, "query", "balance"},
	AmountScale:  oceanplugin.AmountScale,
	CredentialFields: []module.PaymentCredentialField{
		{Key: "merchant_sn", Label: "Merchant SN", Required: true},
		{Key: "api_secret", Label: "API secret", Secret: true, Required: true},
		{Key: "gateway", Label: "Gateway", Required: true},
	},
	Enabled:       func() bool { return true },
	MapCredential: oceanplugin.MapCredential,
	Checkout:      checkout,
	Notify:        notify,
	Query:         query,
	Payout:        payout,
	PayoutNotify:  payoutNotify,
	PayoutQuery:   payoutQuery,
	Balance:       balance,
	PayoutConfirm: payoutConfirm,
}

func checkout(ctx context.Context, req module.PaymentCheckout) (module.PaymentCheckoutResult, error) {
	cfg := oceanplugin.ApplyParams(oceanplugin.DefaultConfig(), req.Params)
	params := cloneParams(req.Params)
	if req.SuccessURL != "" {
		params["success_url"] = req.SuccessURL
		if params["return_url"] == "" {
			params["return_url"] = req.SuccessURL
		}
	}
	// Read back rather than taken from the caller, so the order number built
	// from it now and in a later query sees the precision the database kept.
	row, err := model.Find[payments.Payment](ctx, req.ID)
	if err != nil {
		return module.PaymentCheckoutResult{}, err
	}
	result, err := oceanplugin.Collect(ctx, cfg, oceanplugin.CollectRequest{
		ID: req.ID, CreatedAt: row.CreatedAt, Amount: req.Amount, Currency: req.Currency, Params: params,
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

func notify(r *web.Request) (module.PaymentNotifyResult, error) {
	cfg, err := configForNotify(r, false)
	if err != nil {
		return module.PaymentNotifyResult{}, err
	}
	parsed, err := oceanplugin.ParseCollectNotify(r.Request, cfg)
	if err != nil {
		return module.PaymentNotifyResult{}, err
	}
	return toNotifyResult(parsed), nil
}

func query(ctx context.Context, req module.PaymentQuery) (module.PaymentQueryResult, error) {
	cfg, err := configForQuery(ctx, req, false)
	if err != nil {
		return module.PaymentQueryResult{}, err
	}
	row, err := model.Find[payments.Payment](ctx, req.PaymentID)
	if err != nil {
		return module.PaymentQueryResult{}, err
	}
	result, err := oceanplugin.QueryCollect(ctx, cfg, oceanplugin.QueryRequest{
		PaymentID: row.ID, CreatedAt: row.CreatedAt, ProviderRef: req.ProviderRef,
		MerchantSn: req.MerchantSn, Params: req.Params,
	})
	if err != nil {
		return module.PaymentQueryResult{}, err
	}
	return toQueryResult(result), nil
}

func payout(ctx context.Context, req module.PaymentPayout) (module.PaymentPayoutResult, error) {
	cfg := oceanplugin.ApplyParams(oceanplugin.DefaultConfig(), req.Params)
	row, err := model.Find[payments.Payout](ctx, req.ID)
	if err != nil {
		return module.PaymentPayoutResult{}, fmt.Errorf("%w: %w", module.ErrPayoutRefused, err)
	}
	result, err := oceanplugin.Payout(ctx, cfg, oceanplugin.PayoutRequest{
		ID: req.ID, CreatedAt: row.CreatedAt, Amount: req.Amount, Currency: req.Currency,
		CallbackURL: req.CallbackURL, Params: req.Params,
	})
	if err != nil {
		if !errors.Is(err, oceanplugin.ErrNoAnswer) {
			err = fmt.Errorf("%w: %w", module.ErrPayoutRefused, err)
		}
		return module.PaymentPayoutResult{}, err
	}
	return module.PaymentPayoutResult{ProviderRef: result.ProviderRef, Raw: result.Raw}, nil
}

func payoutNotify(r *web.Request) (module.PaymentNotifyResult, error) {
	cfg, err := configForNotify(r, true)
	if err != nil {
		return module.PaymentNotifyResult{}, err
	}
	parsed, err := oceanplugin.ParsePayoutNotify(r.Request, cfg)
	if err != nil {
		return module.PaymentNotifyResult{}, err
	}
	return toNotifyResult(parsed), nil
}

func payoutQuery(ctx context.Context, req module.PaymentQuery) (module.PaymentQueryResult, error) {
	cfg, err := configForQuery(ctx, req, true)
	if err != nil {
		return module.PaymentQueryResult{}, err
	}
	row, err := model.Find[payments.Payout](ctx, req.PaymentID)
	if err != nil {
		return module.PaymentQueryResult{}, err
	}
	result, err := oceanplugin.QueryPayout(ctx, cfg, oceanplugin.QueryRequest{
		PaymentID: row.ID, CreatedAt: row.CreatedAt, ProviderRef: req.ProviderRef,
		MerchantSn: req.MerchantSn, Params: req.Params,
	})
	if err != nil {
		return module.PaymentQueryResult{}, err
	}
	return toQueryResult(result), nil
}

func balance(ctx context.Context) ([]module.PaymentBalance, error) {
	params, err := payments.ActiveProviderParams(ctx, providerName)
	if err != nil {
		return nil, err
	}
	cfg := oceanplugin.ApplyParams(oceanplugin.DefaultConfig(), params)
	rows, err := oceanplugin.BalanceList(ctx, cfg)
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

func payoutConfirm(r *web.Request) (module.PaymentNotifyResult, error) {
	deny := module.PaymentNotifyResult{Response: web.Text("DENY")}
	cfg, err := configForNotify(r, true)
	if err != nil {
		return module.PaymentNotifyResult{}, err
	}
	parsed, err := oceanplugin.ParsePayoutConfirm(r.Request, cfg)
	if err != nil {
		return deny, nil
	}
	if parsed.RecordID == 0 {
		return deny, nil
	}
	payoutRow, err := model.Find[payments.Payout](r, parsed.RecordID)
	if err != nil {
		if db.IsNotFound(err) {
			return deny, nil
		}
		return module.PaymentNotifyResult{}, err
	}
	if payoutRow.Provider != providerName {
		return deny, nil
	}
	if parsed.Amount > 0 && payoutRow.Amount != parsed.Amount {
		return deny, nil
	}
	return module.PaymentNotifyResult{Response: web.Text("OK")}, nil
}

func configForNotify(r *web.Request, payout bool) (oceanplugin.Config, error) {
	if err := r.ParseForm(); err != nil {
		return oceanplugin.Config{}, err
	}
	params := oceanplugin.FormValues(r.PostForm)
	var recordID int64
	var providerRef string
	if payout {
		recordID = oceanplugin.ParsePrefixedID(params["merchantPaymentSn"], "O")
		providerRef = params["paymentSn"]
	} else {
		recordID = oceanplugin.ParsePrefixedID(params["merchantTradeSn"], "P")
		providerRef = params["tradeSn"]
	}
	return resolveConfig(r, recordID, payout, providerRef)
}

func configForQuery(ctx context.Context, req module.PaymentQuery, payout bool) (oceanplugin.Config, error) {
	cfg := oceanplugin.DefaultConfig()
	if len(req.Params) > 0 {
		cfg = oceanplugin.ApplyParams(cfg, req.Params)
		if cfg.Enabled() {
			return cfg, nil
		}
	}
	return resolveConfig(ctx, req.PaymentID, payout, req.ProviderRef)
}

func resolveConfig(ctx context.Context, recordID int64, payout bool, providerRef string) (oceanplugin.Config, error) {
	cfg := oceanplugin.DefaultConfig()
	var params map[string]string
	var err error
	if recordID > 0 {
		if payout {
			params, err = payments.CredentialParamsForPayoutID(ctx, recordID, providerName)
		} else {
			params, err = payments.CredentialParamsForPaymentID(ctx, recordID, providerName)
		}
	} else if providerRef != "" {
		params, err = paramsByProviderRef(ctx, providerRef, payout)
	}
	if err != nil {
		return cfg, err
	}
	if len(params) == 0 {
		params, err = payments.ActiveProviderParams(ctx, providerName)
		if err != nil {
			return cfg, err
		}
	}
	if len(params) > 0 {
		cfg = oceanplugin.ApplyParams(cfg, params)
	}
	return cfg, nil
}

func paramsByProviderRef(ctx context.Context, providerRef string, payout bool) (map[string]string, error) {
	if payout {
		row, err := model.Query[payments.Payout]().
			Where("provider", "=", providerName).
			Where("provider_ref", "=", providerRef).
			First(ctx)
		if err != nil {
			if db.IsNotFound(err) {
				return nil, nil
			}
			return nil, err
		}
		return payments.ProviderParamsForRecord(ctx, providerName, row.Metadata)
	}
	row, err := model.Query[payments.Payment]().
		Where("provider", "=", providerName).
		Where("provider_ref", "=", providerRef).
		First(ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return payments.ProviderParamsForRecord(ctx, providerName, row.Metadata)
}

func toNotifyResult(parsed oceanplugin.NotifyResult) module.PaymentNotifyResult {
	updates := make([]module.PaymentUpdate, 0, len(parsed.Updates))
	for _, u := range parsed.Updates {
		updates = append(updates, module.PaymentUpdate{
			PaymentID: u.PaymentID, Provider: providerName, ProviderRef: u.ProviderRef,
			Status: u.Status, PaidAmount: u.PaidAmount, Metadata: u.Metadata,
		})
	}
	body := parsed.ResponseBody
	if body == "" {
		body = "SUCCESS"
	}
	return module.PaymentNotifyResult{Updates: updates, Response: web.Text(body)}
}

func toQueryResult(result oceanplugin.QueryResult) module.PaymentQueryResult {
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
	maps.Copy(out, in)
	return out
}
