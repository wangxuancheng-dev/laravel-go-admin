package payagg

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/internal/module"
	"app/internal/tenancy"
	"app/modules/payments"
	"plugins/payagg"
	"plugins/payagg/ocean"
)

const oceanName = "ocean"

var oceanProvider = module.PaymentProvider{
	Name:         oceanName,
	Capabilities: []string{"collect", "payout", "query", "balance"},
	AmountScale:  10000,
	// Env credentials are the install-level default; product checkout can
	// still supply ocean_* params from a DB credential when env is empty.
	Enabled:       func() bool { return true },
	MapCredential: mapOceanCredential,
	Checkout:      oceanCheckout,
	Notify:        oceanNotifyCollect,
	Query:         oceanQueryCollect,
	Payout:        oceanCreatePayout,
	PayoutNotify:  oceanNotifyPayout,
	PayoutQuery:   oceanQueryPayout,
	Balance:       oceanBalance,
	PayoutConfirm: oceanConfirmPayout,
}

func mapOceanCredential(cfg map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range cfg {
		switch k {
		case "merchant_sn":
			out["ocean_merchant_sn"] = v
		case "api_secret":
			out["ocean_api_secret"] = v
		case "gateway":
			out["ocean_gateway"] = v
		default:
			out[k] = v
		}
	}
	return out
}

func oceanConfigFromParams(cfg ocean.Config, params map[string]string) ocean.Config {
	if v := strings.TrimSpace(params["ocean_merchant_sn"]); v != "" {
		cfg.MerchantSn = v
	}
	if v := strings.TrimSpace(params["ocean_api_secret"]); v != "" {
		cfg.APISecret = v
	}
	if v := strings.TrimSpace(params["ocean_gateway"]); v != "" {
		cfg.Gateway = strings.TrimRight(v, "/")
	}
	return cfg
}

func oceanCheckout(ctx context.Context, req module.PaymentCheckout) (module.PaymentCheckoutResult, error) {
	cfg := oceanConfigFromParams(ocean.FromEnv(), req.Params)
	if !cfg.Enabled() {
		return module.PaymentCheckoutResult{}, fmt.Errorf("ocean: merchant credentials required")
	}
	merchantTradeSn := req.Params["merchant_trade_sn"]
	if merchantTradeSn == "" {
		merchantTradeSn = fmt.Sprintf("P%d", req.ID)
	}
	payMethod := req.Params["pay_method"]
	if payMethod == "" {
		payMethod = "QR"
	}
	params := map[string]string{
		"merchantTradeSn": merchantTradeSn,
		"currency":        strings.ToUpper(req.Currency),
		"payMethod":       payMethod,
		"amount":          strconv.FormatInt(req.Amount, 10),
		"callbackUrl":     req.Params["callback_url"],
		"returnUrl":       firstNonEmpty(req.SuccessURL, req.Params["return_url"]),
		"description":     req.Params["description"],
		"userId":          req.Params["user_id"],
		"payerName":       req.Params["payer_name"],
		"payerIdNo":       req.Params["payer_id_no"],
		"payerAccountNo":  req.Params["payer_account_no"],
		"requestContext":  req.Params["request_context"],
	}
	data, err := ocean.CreatePayin(ctx, cfg, params)
	if err != nil {
		return module.PaymentCheckoutResult{}, err
	}
	return checkoutFromPayData(data), nil
}

func checkoutFromPayData(data map[string]string) module.PaymentCheckoutResult {
	out := module.PaymentCheckoutResult{
		ProviderRef: data["tradeSn"],
		Params:      data,
	}
	switch strings.ToUpper(data["payDataType"]) {
	case "URL":
		out.Kind = payments.CheckoutRedirect
		out.URL = data["payData"]
	case "QR", "QR_IMAGE":
		out.Kind = payments.CheckoutQRCode
		out.QRCode = data["payData"]
	default:
		out.Kind = payments.CheckoutParams
	}
	return out
}

func oceanNotifyCollect(r *web.Request) (module.PaymentNotifyResult, error) {
	cfg := ocean.FromEnv()
	if err := r.ParseForm(); err != nil {
		return module.PaymentNotifyResult{}, err
	}
	params := payagg.FormValues(r.PostForm)
	if !payagg.VerifyJustPay(params, cfg.APISecret, params["sign"]) {
		return module.PaymentNotifyResult{}, fmt.Errorf("ocean: bad collect signature")
	}
	status := mapCollectStatus(params["status"])
	result := module.PaymentNotifyResult{Response: web.Text("SUCCESS")}
	if status != payments.StatusPaid && status != payments.StatusFailed {
		return result, nil
	}
	update := module.PaymentUpdate{
		ProviderRef: params["tradeSn"],
		Status:      status,
		Metadata: map[string]string{
			"merchant_trade_sn": params["merchantTradeSn"],
			"paid_amount":       params["paidAmount"],
			"fee":               params["fee"],
			"channel_status":    params["status"],
			"error_msg":         params["errorMsg"],
		},
	}
	if id := parsePrefixedID(params["merchantTradeSn"], "P"); id > 0 {
		update.PaymentID = id
	}
	result.Updates = []module.PaymentUpdate{update}
	return result, nil
}

func oceanQueryCollect(ctx context.Context, req module.PaymentQuery) (module.PaymentQueryResult, error) {
	cfg := ocean.FromEnv()
	sn := firstNonEmpty(req.MerchantSn, req.Params["merchant_trade_sn"])
	if sn == "" && req.PaymentID > 0 {
		sn = fmt.Sprintf("P%d", req.PaymentID)
	}
	if sn == "" {
		return module.PaymentQueryResult{}, fmt.Errorf("ocean: merchant trade sn required")
	}
	data, err := ocean.PayinStatus(ctx, cfg, sn)
	if err != nil {
		return module.PaymentQueryResult{}, err
	}
	return module.PaymentQueryResult{
		ProviderRef: data["tradeSn"],
		Status:      mapCollectStatus(data["status"]),
		Amount:      parseInt64(data["amount"]),
		Currency:    data["currency"],
		PaidAmount:  parseInt64(data["paidAmount"]),
		Fee:         parseInt64(data["fee"]),
		Raw:         data,
	}, nil
}

func oceanCreatePayout(ctx context.Context, req module.PaymentPayout) (module.PaymentPayoutResult, error) {
	cfg := oceanConfigFromParams(ocean.FromEnv(), req.Params)
	if !cfg.Enabled() {
		return module.PaymentPayoutResult{}, fmt.Errorf("ocean: merchant credentials required")
	}
	merchantPaymentSn := req.Params["merchant_payment_sn"]
	if merchantPaymentSn == "" {
		merchantPaymentSn = fmt.Sprintf("O%d", req.ID)
	}
	bankCode := req.Params["bank_code"]
	if unified := req.Params["unified_bank_code"]; unified != "" {
		mapped, ok := ocean.MapBankCode(unified)
		if !ok {
			return module.PaymentPayoutResult{}, fmt.Errorf("ocean: unknown bank %q", unified)
		}
		bankCode = mapped
	}
	params := map[string]string{
		"merchantPaymentSn": merchantPaymentSn,
		"currency":          strings.ToUpper(req.Currency),
		"amount":            strconv.FormatInt(req.Amount, 10),
		"accountType":       req.Params["account_type"],
		"bankCode":          bankCode,
		"bankBranch":        req.Params["bank_branch"],
		"accountNo":         req.Params["account_no"],
		"accountName":       req.Params["account_name"],
		"accountIdNo":       req.Params["account_id_no"],
		"accountPhone":      req.Params["account_phone"],
		"accountEmail":      req.Params["account_email"],
		"description":       req.Params["description"],
		"userId":            req.Params["user_id"],
		"requestContext":    req.Params["request_context"],
		"callbackUrl":       firstNonEmpty(req.CallbackURL, req.Params["callback_url"]),
	}
	if err := payagg.RequireKeys(params, "accountType", "accountNo", "accountName"); err != nil {
		return module.PaymentPayoutResult{}, err
	}
	data, err := ocean.CreatePayout(ctx, cfg, params)
	if err != nil {
		return module.PaymentPayoutResult{}, err
	}
	return module.PaymentPayoutResult{ProviderRef: data["paymentSn"], Raw: data}, nil
}

func oceanNotifyPayout(r *web.Request) (module.PaymentNotifyResult, error) {
	cfg := ocean.FromEnv()
	if err := r.ParseForm(); err != nil {
		return module.PaymentNotifyResult{}, err
	}
	params := payagg.FormValues(r.PostForm)
	if !payagg.VerifyJustPay(params, cfg.APISecret, params["sign"]) {
		return module.PaymentNotifyResult{}, fmt.Errorf("ocean: bad payout signature")
	}
	status := mapPayoutStatus(params["status"])
	result := module.PaymentNotifyResult{Response: web.Text("SUCCESS")}
	if status != payments.PayoutSucceed && status != payments.PayoutFailed {
		return result, nil
	}
	update := module.PaymentUpdate{
		ProviderRef: params["paymentSn"],
		Status:      status,
		Metadata: map[string]string{
			"merchant_payment_sn": params["merchantPaymentSn"],
			"fee":                 params["fee"],
			"channel_status":      params["status"],
			"error_msg":           params["errorMsg"],
		},
	}
	if id := parsePrefixedID(params["merchantPaymentSn"], "O"); id > 0 {
		update.PaymentID = id
	}
	result.Updates = []module.PaymentUpdate{update}
	return result, nil
}

func oceanQueryPayout(ctx context.Context, req module.PaymentQuery) (module.PaymentQueryResult, error) {
	cfg := ocean.FromEnv()
	sn := firstNonEmpty(req.MerchantSn, req.Params["merchant_payment_sn"])
	if sn == "" && req.PaymentID > 0 {
		sn = fmt.Sprintf("O%d", req.PaymentID)
	}
	if sn == "" {
		return module.PaymentQueryResult{}, fmt.Errorf("ocean: merchant payment sn required")
	}
	data, err := ocean.PayoutStatus(ctx, cfg, sn)
	if err != nil {
		return module.PaymentQueryResult{}, err
	}
	return module.PaymentQueryResult{
		ProviderRef: data["paymentSn"],
		Status:      mapPayoutStatus(data["status"]),
		Amount:      parseInt64(data["amount"]),
		Currency:    data["currency"],
		Fee:         parseInt64(data["fee"]),
		Raw:         data,
	}, nil
}

func oceanBalance(ctx context.Context) ([]module.PaymentBalance, error) {
	cfg := ocean.FromEnv()
	rows, err := ocean.Balance(ctx, cfg)
	if err != nil {
		return nil, err
	}
	out := make([]module.PaymentBalance, 0, len(rows))
	for _, row := range rows {
		out = append(out, module.PaymentBalance{
			Currency:          fmt.Sprint(row["currency"]),
			AvailableAmount:   asInt64(row["availableAmount"]),
			UnsettledAmount:   asInt64(row["unsettledAmount"]),
			UnavailableAmount: asInt64(row["unavailableAmount"]),
		})
	}
	return out, nil
}

func oceanConfirmPayout(r *web.Request) (module.PaymentNotifyResult, error) {
	cfg := ocean.FromEnv()
	if err := r.ParseForm(); err != nil {
		return module.PaymentNotifyResult{}, err
	}
	params := payagg.FormValues(r.PostForm)
	deny := module.PaymentNotifyResult{Response: web.Text("DENY")}
	if !payagg.VerifyJustPay(params, cfg.APISecret, params["sign"]) {
		return deny, nil
	}
	sn := params["merchantPaymentSn"]
	id := parsePrefixedID(sn, "O")
	if id == 0 {
		return deny, nil
	}
	platform := tenancy.Platform(r)
	payout, err := model.Find[payments.Payout](platform, id)
	if err != nil {
		if db.IsNotFound(err) {
			return deny, nil
		}
		return module.PaymentNotifyResult{}, err
	}
	if payout.Provider != oceanName {
		return deny, nil
	}
	amount, _ := strconv.ParseInt(params["amount"], 10, 64)
	if amount > 0 && payout.Amount != amount {
		return deny, nil
	}
	return module.PaymentNotifyResult{Response: web.Text("OK")}, nil
}

func mapCollectStatus(status string) string {
	switch strings.ToUpper(status) {
	case "PAID":
		return payments.StatusPaid
	case "PAY_FAILED", "REFUNDED":
		return payments.StatusFailed
	default:
		return payments.StatusPending
	}
}

func mapPayoutStatus(status string) string {
	switch strings.ToUpper(status) {
	case "SUCCEED", "SUCCESS", "PAID":
		return payments.PayoutSucceed
	case "FAILED":
		return payments.PayoutFailed
	case "AUDITING", "PENDING", "PROCESSING":
		return payments.PayoutProcessing
	default:
		return payments.PayoutPending
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func parsePrefixedID(sn, prefix string) int64 {
	if !strings.HasPrefix(sn, prefix) {
		return 0
	}
	id, _ := strconv.ParseInt(strings.TrimPrefix(sn, prefix), 10, 64)
	return id
}

func parseInt64(s string) int64 {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '.'); i >= 0 {
		s = s[:i]
	}
	n, _ := strconv.ParseInt(s, 10, 64)
	return n
}

func asInt64(v any) int64 {
	switch n := v.(type) {
	case float64:
		return int64(n)
	case int64:
		return n
	case int:
		return int64(n)
	case string:
		return parseInt64(n)
	default:
		return parseInt64(fmt.Sprint(v))
	}
}
