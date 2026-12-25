package ocean

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// AmountScale is 厘: 1 currency unit = 10000.
const AmountScale int64 = 10000

// CollectRequest starts a collect / pay-in.
type CollectRequest struct {
	ID        int64
	CreatedAt time.Time // when our record was made; see MerchantSn
	Amount    int64
	Currency  string
	Params    map[string]string
}

// CollectResult is what the channel returns for checkout.
type CollectResult struct {
	ProviderRef string
	Kind        string // redirect | qrcode | params
	URL         string
	QRCode      string
	Raw         map[string]string
}

// PayoutRequest starts a disbursement.
type PayoutRequest struct {
	ID          int64
	CreatedAt   time.Time
	Amount      int64
	Currency    string
	CallbackURL string
	Params      map[string]string
}

// PayoutResult is the channel's accept of a payout create.
type PayoutResult struct {
	ProviderRef string
	Raw         map[string]string
}

// QueryRequest looks up a collect or payout.
type QueryRequest struct {
	PaymentID   int64
	CreatedAt   time.Time
	ProviderRef string
	MerchantSn  string
	Params      map[string]string
}

// QueryResult is the channel's view of an order.
type QueryResult struct {
	ProviderRef string
	Status      string
	Amount      int64
	Currency    string
	PaidAmount  int64
	Fee         int64
	Raw         map[string]string
}

// NotifyUpdate is one paid/failed transition the host should apply.
type NotifyUpdate struct {
	PaymentID   int64
	ProviderRef string
	Status      string
	PaidAmount  int64
	Metadata    map[string]string
}

// NotifyResult is a verified callback payload plus the HTTP body the channel expects.
type NotifyResult struct {
	Updates      []NotifyUpdate
	ResponseBody string
	StatusCode   int // 0 means 200
}

// Balance is one currency wallet row.
type Balance struct {
	Currency          string
	AvailableAmount   int64
	UnsettledAmount   int64
	UnavailableAmount int64
}

// ConfirmParse is a verified payout-confirm callback before the host checks its DB.
type ConfirmParse struct {
	RecordID int64
	Amount   int64
	Raw      map[string]string
}

// Collect creates a pay-in order.
func Collect(ctx context.Context, cfg Config, req CollectRequest) (CollectResult, error) {
	if !cfg.Enabled() {
		return CollectResult{}, fmt.Errorf("ocean: merchant credentials required")
	}
	merchantTradeSn := req.Params["merchant_trade_sn"]
	if merchantTradeSn == "" {
		merchantTradeSn = MerchantSn("P", req.ID, req.CreatedAt)
	}
	payMethod := req.Params["pay_method"]
	if payMethod == "" {
		payMethod = "QR"
	}
	bankCode := req.Params["bank_code"]
	if unified := req.Params["unified_bank_code"]; unified != "" {
		mapped, ok := MapBankCode(unified)
		if !ok {
			return CollectResult{}, fmt.Errorf("ocean: unknown bank %q", unified)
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
		return CollectResult{}, err
	}
	out := CollectResult{ProviderRef: data["tradeSn"], Raw: data}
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

// ParseCollectNotify verifies and parses a collect callback.
func ParseCollectNotify(r *http.Request, cfg Config) (NotifyResult, error) {
	if err := r.ParseForm(); err != nil {
		return NotifyResult{}, err
	}
	params := FormValues(r.PostForm)
	if !VerifySortedMD5(params, cfg.APISecret, params["sign"]) {
		return NotifyResult{}, fmt.Errorf("ocean: bad collect signature")
	}
	status := mapCollectStatus(params["status"])
	result := NotifyResult{ResponseBody: "SUCCESS", StatusCode: 200}
	if status != "paid" && status != "failed" {
		return result, nil
	}
	update := NotifyUpdate{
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
	if id := ParsePrefixedID(params["merchantTradeSn"], "P"); id > 0 {
		update.PaymentID = id
	}
	result.Updates = []NotifyUpdate{update}
	return result, nil
}

// QueryCollect looks up a pay-in by merchant trade sn.
func QueryCollect(ctx context.Context, cfg Config, req QueryRequest) (QueryResult, error) {
	sn := firstNonEmpty(req.MerchantSn, req.Params["merchant_trade_sn"])
	if sn == "" && req.PaymentID > 0 {
		sn = MerchantSn("P", req.PaymentID, req.CreatedAt)
	}
	if sn == "" {
		return QueryResult{}, fmt.Errorf("ocean: merchant trade sn required")
	}
	data, err := PayinStatus(ctx, cfg, sn)
	if err != nil {
		return QueryResult{}, err
	}
	return QueryResult{
		ProviderRef: data["tradeSn"],
		Status:      mapCollectStatus(data["status"]),
		Amount:      parseInt64(data["amount"]),
		Currency:    data["currency"],
		PaidAmount:  parseInt64(data["paidAmount"]),
		Fee:         parseInt64(data["fee"]),
		Raw:         data,
	}, nil
}

// Payout creates a disbursement order.
func Payout(ctx context.Context, cfg Config, req PayoutRequest) (PayoutResult, error) {
	if !cfg.Enabled() {
		return PayoutResult{}, fmt.Errorf("ocean: merchant credentials required")
	}
	merchantPaymentSn := req.Params["merchant_payment_sn"]
	if merchantPaymentSn == "" {
		merchantPaymentSn = MerchantSn("O", req.ID, req.CreatedAt)
	}
	bankCode := req.Params["bank_code"]
	if unified := req.Params["unified_bank_code"]; unified != "" {
		mapped, ok := MapBankCode(unified)
		if !ok {
			return PayoutResult{}, fmt.Errorf("ocean: unknown bank %q", unified)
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
	if err := RequireKeys(params, "accountType", "accountNo", "accountName"); err != nil {
		return PayoutResult{}, err
	}
	data, err := CreatePayout(ctx, cfg, params)
	if err != nil {
		return PayoutResult{}, err
	}
	return PayoutResult{ProviderRef: data["paymentSn"], Raw: data}, nil
}

// ParsePayoutNotify verifies and parses a payout callback.
func ParsePayoutNotify(r *http.Request, cfg Config) (NotifyResult, error) {
	if err := r.ParseForm(); err != nil {
		return NotifyResult{}, err
	}
	params := FormValues(r.PostForm)
	if !VerifySortedMD5(params, cfg.APISecret, params["sign"]) {
		return NotifyResult{}, fmt.Errorf("ocean: bad payout signature")
	}
	status := mapPayoutStatus(params["status"])
	result := NotifyResult{ResponseBody: "SUCCESS", StatusCode: 200}
	if status != "succeed" && status != "failed" {
		return result, nil
	}
	update := NotifyUpdate{
		ProviderRef: params["paymentSn"],
		Status:      status,
		Metadata: map[string]string{
			"merchant_payment_sn": params["merchantPaymentSn"],
			"fee":                 params["fee"],
			"channel_status":      params["status"],
			"error_msg":           params["errorMsg"],
		},
	}
	if id := ParsePrefixedID(params["merchantPaymentSn"], "O"); id > 0 {
		update.PaymentID = id
	}
	result.Updates = []NotifyUpdate{update}
	return result, nil
}

// QueryPayout looks up a payout by merchant payment sn.
func QueryPayout(ctx context.Context, cfg Config, req QueryRequest) (QueryResult, error) {
	sn := firstNonEmpty(req.MerchantSn, req.Params["merchant_payment_sn"])
	if sn == "" && req.PaymentID > 0 {
		sn = MerchantSn("O", req.PaymentID, req.CreatedAt)
	}
	if sn == "" {
		return QueryResult{}, fmt.Errorf("ocean: merchant payment sn required")
	}
	data, err := PayoutStatus(ctx, cfg, sn)
	if err != nil {
		return QueryResult{}, err
	}
	return QueryResult{
		ProviderRef: data["paymentSn"],
		Status:      mapPayoutStatus(data["status"]),
		Amount:      parseInt64(data["amount"]),
		Currency:    data["currency"],
		Fee:         parseInt64(data["fee"]),
		Raw:         data,
	}, nil
}

// BalanceList returns wallet balances per currency.
func BalanceList(ctx context.Context, cfg Config) ([]Balance, error) {
	rows, err := FetchBalance(ctx, cfg)
	if err != nil {
		return nil, err
	}
	out := make([]Balance, 0, len(rows))
	for _, row := range rows {
		out = append(out, Balance{
			Currency:          fmt.Sprint(row["currency"]),
			AvailableAmount:   asInt64(row["availableAmount"]),
			UnsettledAmount:   asInt64(row["unsettledAmount"]),
			UnavailableAmount: asInt64(row["unavailableAmount"]),
		})
	}
	return out, nil
}

// ParsePayoutConfirm verifies a payout-confirm callback.
func ParsePayoutConfirm(r *http.Request, cfg Config) (ConfirmParse, error) {
	if err := r.ParseForm(); err != nil {
		return ConfirmParse{}, err
	}
	params := FormValues(r.PostForm)
	if !VerifySortedMD5(params, cfg.APISecret, params["sign"]) {
		return ConfirmParse{}, fmt.Errorf("ocean: bad confirm signature")
	}
	id := ParsePrefixedID(params["merchantPaymentSn"], "O")
	amount, _ := strconv.ParseInt(params["amount"], 10, 64)
	return ConfirmParse{RecordID: id, Amount: amount, Raw: params}, nil
}

// MerchantSn is the order number for our record id: prefix P for a collect, O
// for a payout. The creation time keeps numbers apart when workspaces sharing a
// merchant reuse ids, and is the same each time the order is asked about.
func MerchantSn(prefix string, id int64, createdAt time.Time) string {
	return prefix + strconv.FormatInt(id, 10) + "T" + strconv.FormatInt(createdAt.Unix(), 10)
}

// ParsePrefixedID extracts the id from a MerchantSn (e.g. P123T1700000000 → 123).
func ParsePrefixedID(sn, prefix string) int64 {
	rest, ok := strings.CutPrefix(sn, prefix)
	if !ok {
		return 0
	}
	idPart, _, _ := strings.Cut(rest, "T")
	id, _ := strconv.ParseInt(idPart, 10, 64)
	return id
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
