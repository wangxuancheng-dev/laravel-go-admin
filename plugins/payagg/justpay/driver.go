package justpay

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"plugins/payagg"
)

const name = "justpay"

func init() {
	payagg.Register(Driver{})
}

// Driver implements payagg.Driver for a JustPay-protocol channel with its own
// JUSTPAY_* credentials, independent of the ocean driver. Refund and statement
// endpoints are not in the integration docs we have, so they stay
// unsupported (and unadvertised) until they are: the host falls back to a
// manual refund record, and reconciles by querying pending orders.
type Driver struct{ payagg.Unsupported }

func (Driver) Name() string       { return name }
func (Driver) AmountScale() int64 { return 10000 }
func (Driver) Capabilities() []string {
	return []string{"collect", "payout", "query", "balance"}
}

func (Driver) MapCredential(cfg map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range cfg {
		switch k {
		case "merchant_sn":
			out["justpay_merchant_sn"] = v
		case "api_secret":
			out["justpay_api_secret"] = v
		case "gateway":
			out["justpay_gateway"] = v
		default:
			out[k] = v
		}
	}
	return out
}

func (Driver) ApplyParams(cfg payagg.Config, params map[string]string) payagg.Config {
	if v := strings.TrimSpace(params["justpay_merchant_sn"]); v != "" {
		cfg.MerchantSn = v
	}
	if v := strings.TrimSpace(params["justpay_api_secret"]); v != "" {
		cfg.APISecret = v
	}
	if v := strings.TrimSpace(params["justpay_gateway"]); v != "" {
		cfg.Gateway = strings.TrimRight(v, "/")
	}
	return cfg
}

func (d Driver) Collect(ctx context.Context, cfg payagg.Config, req payagg.CollectRequest) (payagg.CollectResult, error) {
	if !cfg.Enabled() {
		return payagg.CollectResult{}, fmt.Errorf("justpay: merchant credentials required")
	}
	merchantTradeSn := req.Params["merchant_trade_sn"]
	if merchantTradeSn == "" {
		merchantTradeSn = fmt.Sprintf("P%d", req.ID)
	}
	payMethod := req.Params["pay_method"]
	if payMethod == "" {
		payMethod = "QR"
	}
	bankCode := req.Params["bank_code"]
	if unified := req.Params["unified_bank_code"]; unified != "" {
		mapped, ok := MapBankCode(unified)
		if !ok {
			return payagg.CollectResult{}, fmt.Errorf("justpay: unknown bank %q", unified)
		}
		bankCode = mapped
	}
	params := map[string]string{
		"merchantTradeSn": merchantTradeSn,
		"currency":        strings.ToUpper(req.Currency),
		"payMethod":       payMethod,
		"amount":          strconv.FormatInt(req.Amount, 10),
		"bankCode":        bankCode,
		"callbackUrl":     req.Params["callback_url"],
		"returnUrl":       firstNonEmpty(req.Params["return_url"], req.Params["success_url"]),
		"description":     req.Params["description"],
		"userId":          req.Params["user_id"],
		"payerName":       req.Params["payer_name"],
		"payerIdNo":       req.Params["payer_id_no"],
		"payerAccountNo":  req.Params["payer_account_no"],
		"requestContext":  req.Params["request_context"],
	}
	data, err := CreatePayin(ctx, cfg, params)
	if err != nil {
		return payagg.CollectResult{}, err
	}
	out := payagg.CollectResult{ProviderRef: data["tradeSn"], Raw: data}
	switch strings.ToUpper(data["payDataType"]) {
	case "URL":
		out.Kind = "redirect"
		out.URL = data["payData"]
	case "QR", "QR_IMAGE":
		out.Kind = "qrcode"
		out.QRCode = data["payData"]
	default:
		out.Kind = "params"
	}
	return out, nil
}

func (Driver) ParseCollectNotify(r *http.Request, cfg payagg.Config) (payagg.NotifyResult, error) {
	if err := r.ParseForm(); err != nil {
		return payagg.NotifyResult{}, err
	}
	params := payagg.FormValues(r.PostForm)
	if !payagg.VerifyJustPay(params, cfg.APISecret, params["sign"]) {
		return payagg.NotifyResult{}, fmt.Errorf("justpay: bad collect signature")
	}
	status := mapCollectStatus(params["status"])
	result := payagg.NotifyResult{ResponseBody: "SUCCESS", StatusCode: 200}
	if status != "paid" && status != "failed" {
		return result, nil
	}
	update := payagg.NotifyUpdate{
		ProviderRef: params["tradeSn"],
		Status:      status,
		PaidAmount:  parseInt64(params["paidAmount"]),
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
	result.Updates = []payagg.NotifyUpdate{update}
	return result, nil
}

func (Driver) QueryCollect(ctx context.Context, cfg payagg.Config, req payagg.QueryRequest) (payagg.QueryResult, error) {
	sn := firstNonEmpty(req.MerchantSn, req.Params["merchant_trade_sn"])
	if sn == "" && req.PaymentID > 0 {
		sn = fmt.Sprintf("P%d", req.PaymentID)
	}
	if sn == "" {
		return payagg.QueryResult{}, fmt.Errorf("justpay: merchant trade sn required")
	}
	data, err := PayinStatus(ctx, cfg, sn)
	if err != nil {
		return payagg.QueryResult{}, err
	}
	return payagg.QueryResult{
		ProviderRef: data["tradeSn"],
		Status:      mapCollectStatus(data["status"]),
		Amount:      parseInt64(data["amount"]),
		Currency:    data["currency"],
		PaidAmount:  parseInt64(data["paidAmount"]),
		Fee:         parseInt64(data["fee"]),
		Raw:         data,
	}, nil
}

func (d Driver) Payout(ctx context.Context, cfg payagg.Config, req payagg.PayoutRequest) (payagg.PayoutResult, error) {
	if !cfg.Enabled() {
		return payagg.PayoutResult{}, fmt.Errorf("justpay: merchant credentials required")
	}
	merchantPaymentSn := req.Params["merchant_payment_sn"]
	if merchantPaymentSn == "" {
		merchantPaymentSn = fmt.Sprintf("O%d", req.ID)
	}
	bankCode := req.Params["bank_code"]
	if unified := req.Params["unified_bank_code"]; unified != "" {
		mapped, ok := MapBankCode(unified)
		if !ok {
			return payagg.PayoutResult{}, fmt.Errorf("justpay: unknown bank %q", unified)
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
		return payagg.PayoutResult{}, err
	}
	data, err := CreatePayout(ctx, cfg, params)
	if err != nil {
		return payagg.PayoutResult{}, err
	}
	return payagg.PayoutResult{ProviderRef: data["paymentSn"], Raw: data}, nil
}

func (Driver) ParsePayoutNotify(r *http.Request, cfg payagg.Config) (payagg.NotifyResult, error) {
	if err := r.ParseForm(); err != nil {
		return payagg.NotifyResult{}, err
	}
	params := payagg.FormValues(r.PostForm)
	if !payagg.VerifyJustPay(params, cfg.APISecret, params["sign"]) {
		return payagg.NotifyResult{}, fmt.Errorf("justpay: bad payout signature")
	}
	status := mapPayoutStatus(params["status"])
	result := payagg.NotifyResult{ResponseBody: "SUCCESS", StatusCode: 200}
	if status != "succeed" && status != "failed" {
		return result, nil
	}
	update := payagg.NotifyUpdate{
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
	result.Updates = []payagg.NotifyUpdate{update}
	return result, nil
}

func (Driver) QueryPayout(ctx context.Context, cfg payagg.Config, req payagg.QueryRequest) (payagg.QueryResult, error) {
	sn := firstNonEmpty(req.MerchantSn, req.Params["merchant_payment_sn"])
	if sn == "" && req.PaymentID > 0 {
		sn = fmt.Sprintf("O%d", req.PaymentID)
	}
	if sn == "" {
		return payagg.QueryResult{}, fmt.Errorf("justpay: merchant payment sn required")
	}
	data, err := PayoutStatus(ctx, cfg, sn)
	if err != nil {
		return payagg.QueryResult{}, err
	}
	return payagg.QueryResult{
		ProviderRef: data["paymentSn"],
		Status:      mapPayoutStatus(data["status"]),
		Amount:      parseInt64(data["amount"]),
		Currency:    data["currency"],
		Fee:         parseInt64(data["fee"]),
		Raw:         data,
	}, nil
}

func (Driver) Balance(ctx context.Context, cfg payagg.Config) ([]payagg.Balance, error) {
	rows, err := FetchBalance(ctx, cfg)
	if err != nil {
		return nil, err
	}
	out := make([]payagg.Balance, 0, len(rows))
	for _, row := range rows {
		out = append(out, payagg.Balance{
			Currency:          fmt.Sprint(row["currency"]),
			AvailableAmount:   asInt64(row["availableAmount"]),
			UnsettledAmount:   asInt64(row["unsettledAmount"]),
			UnavailableAmount: asInt64(row["unavailableAmount"]),
		})
	}
	return out, nil
}

func (Driver) ParsePayoutConfirm(r *http.Request, cfg payagg.Config) (payagg.ConfirmParse, error) {
	if err := r.ParseForm(); err != nil {
		return payagg.ConfirmParse{}, err
	}
	params := payagg.FormValues(r.PostForm)
	if !payagg.VerifyJustPay(params, cfg.APISecret, params["sign"]) {
		return payagg.ConfirmParse{}, fmt.Errorf("justpay: bad confirm signature")
	}
	id := parsePrefixedID(params["merchantPaymentSn"], "O")
	amount, _ := strconv.ParseInt(params["amount"], 10, 64)
	return payagg.ConfirmParse{RecordID: id, Amount: amount, Raw: params}, nil
}

func mapCollectStatus(status string) string {
	switch strings.ToUpper(status) {
	case "PAID":
		return "paid"
	case "PAY_FAILED", "REFUNDED":
		return "failed"
	default:
		return "pending"
	}
}

func mapPayoutStatus(status string) string {
	switch strings.ToUpper(status) {
	case "SUCCEED", "SUCCESS", "PAID":
		return "succeed"
	case "FAILED":
		return "failed"
	case "AUDITING", "PENDING", "PROCESSING":
		return "processing"
	default:
		return "pending"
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
