package alipay

import (
	"cmp"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/httpclient"
)

// RoundTripper, when set by the host app, wraps outbound OpenAPI calls so
// private and metadata targets can be refused at dial time.
var RoundTripper http.RoundTripper

func withSafeTransport(c *httpclient.Client) *httpclient.Client {
	if RoundTripper == nil {
		return c
	}
	return c.Transport(RoundTripper)
}

const (
	MethodPage = "page"
	MethodWap  = "wap"
	MethodQR   = "qr"

	defaultGateway = "https://openapi.alipay.com/gateway.do"
)

// Config is one Alipay application. Credentials come from a payment
// credential the app maps onto WithParams.
type Config struct {
	AppID string
	// PrivateKey is the application's RSA2 private key (PEM, or the bare
	// base64 Alipay's key tool prints).
	PrivateKey string
	// AlipayPublicKey verifies notifications and responses.
	AlipayPublicKey string
	// Gateway is the OpenAPI endpoint; the sandbox and tests point it elsewhere.
	Gateway   string
	NotifyURL string
	ReturnURL string
	// SellerID, when set, must match the notification's seller_id.
	SellerID string
	// PayMethod is the default trade type: page, wap or qr.
	PayMethod string
}

// DefaultConfig returns non-secret Alipay defaults.
func DefaultConfig() Config {
	return Config{
		Gateway:   defaultGateway,
		PayMethod: MethodPage,
	}
}

// FromEnv is an alias of DefaultConfig. Merchant secrets live in admin
// payment credentials, not environment variables.
func FromEnv() Config { return DefaultConfig() }

func normalizeKey(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(s, `\n`, "\n"))
}

// WithParams overlays a credential's fields (app_id, private_key,
// alipay_public_key, gateway, seller_id, pay_method) onto c.
func (c Config) WithParams(p map[string]string) Config {
	set := func(dst *string, key string, isKey bool) {
		if v := strings.TrimSpace(p[key]); v != "" {
			if isKey {
				v = normalizeKey(v)
			}
			*dst = v
		}
	}
	set(&c.AppID, "app_id", false)
	set(&c.PrivateKey, "private_key", true)
	set(&c.AlipayPublicKey, "alipay_public_key", true)
	set(&c.Gateway, "gateway", false)
	set(&c.SellerID, "seller_id", false)
	set(&c.PayMethod, "pay_method", false)
	if c.Gateway == "" {
		c.Gateway = defaultGateway
	}
	if c.PayMethod == "" {
		c.PayMethod = MethodPage
	}
	return c
}

// Enabled reports whether the application can create trades.
func (c Config) Enabled() bool {
	return c.AppID != "" && c.PrivateKey != ""
}

// OutTradeNo is the merchant order number for payment id, at most 32
// characters for ids of up to 10 digits. Tenants on one Alipay app reuse ids, and
// two orders sharing a number would both read as paid once either is, so the
// suffix is random as well as timed.
func OutTradeNo(id int64, now time.Time) string {
	return "P" + strconv.FormatInt(id, 10) + "T" + strconv.FormatInt(now.Unix(), 10) + rand.Text()[:10]
}

// PaymentID returns the payment id inside an OutTradeNo, or 0.
func PaymentID(sn string) int64 {
	rest, ok := strings.CutPrefix(sn, "P")
	if !ok {
		return 0
	}
	idPart, _, _ := strings.Cut(rest, "T")
	id, _ := strconv.ParseInt(idPart, 10, 64)
	return id
}

// FenToYuan formats a minor-unit amount as Alipay's decimal string.
func FenToYuan(fen int64) string {
	sign := ""
	if fen < 0 {
		sign, fen = "-", -fen
	}
	return fmt.Sprintf("%s%d.%02d", sign, fen/100, fen%100)
}

// YuanToFen parses Alipay's decimal amount into the minor unit, exactly.
func YuanToFen(s string) (int64, error) {
	s = strings.TrimSpace(s)
	whole, frac, _ := strings.Cut(s, ".")
	if whole == "" || len(frac) > 2 {
		return 0, fmt.Errorf("alipay: bad amount %q", s)
	}
	frac += strings.Repeat("0", 2-len(frac))
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("alipay: bad amount %q", s)
	}
	f, err := strconv.ParseInt(frac, 10, 64)
	if err != nil || f < 0 {
		return 0, fmt.Errorf("alipay: bad amount %q", s)
	}
	return w*100 + f, nil
}

// NormalizeMethod maps a product's pay method onto page, wap or qr.
func NormalizeMethod(m string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(m)) {
	case "", "page", "pc", "web":
		return MethodPage, nil
	case "wap", "h5":
		return MethodWap, nil
	case "qr", "qrcode", "precreate":
		return MethodQR, nil
	}
	return "", fmt.Errorf("alipay: unknown pay method %q", m)
}

// Trade is one charge in the currency's minor unit (fen).
type Trade struct {
	OutTradeNo string
	Subject    string
	Amount     int64
	NotifyURL  string
	ReturnURL  string
	// Method is page, wap or qr (default: the config's PayMethod).
	Method string
}

// Charge tells the page how to collect: URL to redirect to (page, wap) or
// QRCode content to render (qr).
type Charge struct {
	Method string
	URL    string
	QRCode string
}

// CreateTrade starts a trade. Page and wap are signed redirect URLs and need
// no call to Alipay; qr asks Alipay to precreate the trade.
func CreateTrade(ctx context.Context, cfg Config, in Trade) (Charge, error) {
	if !cfg.Enabled() {
		return Charge{}, errors.New("alipay: app credentials missing")
	}
	method, err := NormalizeMethod(cmp.Or(in.Method, cfg.PayMethod))
	if err != nil {
		return Charge{}, err
	}
	if in.NotifyURL == "" {
		return Charge{}, errors.New("alipay: notify url required")
	}
	biz := map[string]any{
		"out_trade_no": in.OutTradeNo,
		"total_amount": FenToYuan(in.Amount),
		"subject":      in.Subject,
	}
	switch method {
	case MethodPage:
		biz["product_code"] = "FAST_INSTANT_TRADE_PAY"
		u, err := cfg.signedURL("alipay.trade.page.pay", biz, in.NotifyURL, in.ReturnURL, time.Now())
		return Charge{Method: method, URL: u}, err
	case MethodWap:
		biz["product_code"] = "QUICK_WAP_WAY"
		u, err := cfg.signedURL("alipay.trade.wap.pay", biz, in.NotifyURL, in.ReturnURL, time.Now())
		return Charge{Method: method, URL: u}, err
	}
	var out struct {
		QRCode string `json:"qr_code"`
	}
	if err := call(ctx, cfg, "alipay.trade.precreate", biz, in.NotifyURL, &out); err != nil {
		return Charge{}, err
	}
	if out.QRCode == "" {
		return Charge{}, errors.New("alipay: no qr_code in response")
	}
	return Charge{Method: method, QRCode: out.QRCode}, nil
}

// Trade status values Alipay reports.
const (
	tradeSuccess  = "TRADE_SUCCESS"
	tradeFinished = "TRADE_FINISHED"
	tradeClosed   = "TRADE_CLOSED"
)

// Transaction is a trade as the query API and notifications report it.
type Transaction struct {
	AppID       string `json:"app_id"`
	SellerID    string `json:"seller_id"`
	OutTradeNo  string `json:"out_trade_no"`
	TradeNo     string `json:"trade_no"`
	TradeStatus string `json:"trade_status"`
	// TotalAmount is Alipay's decimal yuan string; use AmountFen.
	TotalAmount string `json:"total_amount"`
	// A trade notification sent because of a refund carries OutBizNo (the
	// refund request number), RefundFee (yuan refunded so far) and GmtRefund.
	OutBizNo  string `json:"out_biz_no"`
	RefundFee string `json:"refund_fee"`
	GmtRefund string `json:"gmt_refund"`
}

// IsRefund reports whether the notification reports a refund rather than a
// payment: its trade_status is then TRADE_CLOSED (fully refunded) or
// TRADE_SUCCESS (partly), neither of which says anything new about the payment.
func (t Transaction) IsRefund() bool { return t.GmtRefund != "" || t.RefundFee != "" }

// Status maps trade_status onto the payment core's paid / failed / pending.
func (t Transaction) Status() string {
	switch t.TradeStatus {
	case tradeSuccess, tradeFinished:
		return "paid"
	case tradeClosed:
		return "failed"
	}
	return "pending"
}

// AmountFen is the order total in the minor unit.
func (t Transaction) AmountFen() (int64, error) { return YuanToFen(t.TotalAmount) }

// QueryTrade looks a trade up by merchant order number.
func QueryTrade(ctx context.Context, cfg Config, outTradeNo string) (Transaction, error) {
	if !cfg.Enabled() {
		return Transaction{}, errors.New("alipay: app credentials missing")
	}
	var out Transaction
	if err := call(ctx, cfg, "alipay.trade.query", map[string]any{"out_trade_no": outTradeNo}, "", &out); err != nil {
		return Transaction{}, err
	}
	return out, nil
}

// RefundRequest returns Amount (fen) of the trade OutTradeNo.
type RefundRequest struct {
	OutTradeNo string
	// OutRequestNo identifies the refund; Alipay treats a repeat as the same
	// refund, so retrying with it is safe.
	OutRequestNo string
	Amount       int64
	Reason       string
}

// RefundNo is the merchant refund request number for a refund of the trade
// outTradeNo. The trade number carries the time suffix, so tenants never collide.
func RefundNo(refundID int64, outTradeNo string) string {
	return "R" + strconv.FormatInt(refundID, 10) + "-" + outTradeNo
}

// RefundResult is Alipay's accept of a refund.
type RefundResult struct {
	TradeNo    string `json:"trade_no"`
	OutTradeNo string `json:"out_trade_no"`
	// FundChange is "Y" once money moved back to the buyer.
	FundChange string `json:"fund_change"`
}

// Status maps fund_change onto the payment core's refunded / pending.
func (r RefundResult) Status() string {
	if r.FundChange == "Y" {
		return "refunded"
	}
	return "pending"
}

// Refund asks Alipay to return money for a paid trade. Alipay says "N" for a
// refund it already made too, so one that changed nothing is looked up.
func Refund(ctx context.Context, cfg Config, in RefundRequest) (RefundResult, error) {
	if !cfg.Enabled() {
		return RefundResult{}, errors.New("alipay: app credentials missing")
	}
	if in.OutTradeNo == "" || in.OutRequestNo == "" {
		return RefundResult{}, errors.New("alipay: trade and refund numbers required")
	}
	if in.Amount <= 0 {
		return RefundResult{}, fmt.Errorf("alipay: cannot refund %d", in.Amount)
	}
	biz := map[string]any{
		"out_trade_no":   in.OutTradeNo,
		"out_request_no": in.OutRequestNo,
		"refund_amount":  FenToYuan(in.Amount),
	}
	if in.Reason != "" {
		biz["refund_reason"] = in.Reason
	}
	var out RefundResult
	if err := call(ctx, cfg, "alipay.trade.refund", biz, "", &out); err != nil {
		return RefundResult{}, err
	}
	if out.FundChange != "Y" {
		var made struct {
			Status string `json:"refund_status"`
		}
		query := map[string]any{"out_trade_no": in.OutTradeNo, "out_request_no": in.OutRequestNo}
		// Accepted either way: without an answer it stays pending.
		if err := call(ctx, cfg, "alipay.trade.fastpay.refund.query", query, "", &made); err == nil && made.Status == "REFUND_SUCCESS" {
			out.FundChange = "Y"
		}
	}
	return out, nil
}

// VerifyNotify checks the RSA2 signature on a notification's form fields and
// that it is addressed to this app (and seller, when set).
func VerifyNotify(cfg Config, form map[string]string) (Transaction, error) {
	if cfg.AlipayPublicKey == "" {
		return Transaction{}, errors.New("alipay: public key missing")
	}
	sig := form["sign"]
	if sig == "" {
		return Transaction{}, errors.New("alipay: missing signature")
	}
	if t := form["sign_type"]; t != "" && t != "RSA2" {
		return Transaction{}, fmt.Errorf("alipay: unsupported sign type %q", t)
	}
	signed := map[string]string{}
	for k, v := range form {
		if k != "sign" && k != "sign_type" {
			signed[k] = v
		}
	}
	if err := verify(cfg.AlipayPublicKey, signContent(signed), sig); err != nil {
		return Transaction{}, err
	}
	if cfg.AppID == "" || form["app_id"] != cfg.AppID {
		return Transaction{}, errors.New("alipay: notification is for another app")
	}
	if cfg.SellerID != "" && form["seller_id"] != cfg.SellerID {
		return Transaction{}, errors.New("alipay: notification is for another seller")
	}
	return Transaction{
		AppID: form["app_id"], SellerID: form["seller_id"], OutTradeNo: form["out_trade_no"],
		TradeNo: form["trade_no"], TradeStatus: form["trade_status"], TotalAmount: form["total_amount"],
		OutBizNo: form["out_biz_no"], RefundFee: form["refund_fee"], GmtRefund: form["gmt_refund"],
	}, nil
}

func (c Config) params(method string, biz map[string]any, notifyURL, returnURL string, now time.Time) (map[string]string, error) {
	content, err := json.Marshal(biz)
	if err != nil {
		return nil, err
	}
	p := map[string]string{
		"app_id":      c.AppID,
		"method":      method,
		"format":      "JSON",
		"charset":     "utf-8",
		"sign_type":   "RSA2",
		"timestamp":   now.In(time.FixedZone("CST", 8*3600)).Format("2006-01-02 15:04:05"),
		"version":     "1.0",
		"notify_url":  notifyURL,
		"return_url":  returnURL,
		"biz_content": string(content),
	}
	sig, err := sign(c.PrivateKey, signContent(p))
	if err != nil {
		return nil, err
	}
	p["sign"] = sig
	return p, nil
}

func (c Config) signedURL(method string, biz map[string]any, notifyURL, returnURL string, now time.Time) (string, error) {
	p, err := c.params(method, biz, cmp.Or(notifyURL, c.NotifyURL), cmp.Or(returnURL, c.ReturnURL), now)
	if err != nil {
		return "", err
	}
	values := url.Values{}
	for k, v := range p {
		if v != "" {
			values.Set(k, v)
		}
	}
	return cmp.Or(c.Gateway, defaultGateway) + "?" + values.Encode(), nil
}

// APIError is an error answer from Alipay.
type APIError struct {
	Code, SubCode, Message string
}

func (e *APIError) Error() string {
	return "alipay: " + cmp.Or(e.SubCode, e.Code) + ": " + e.Message
}

// ErrNoAnswer means a request may have reached Alipay but its outcome is
// unknown (a timeout, a system error, an answer that can't be trusted).
var ErrNoAnswer = errors.New("alipay: no answer")

// call posts a signed request and decodes the <method>_response node into out,
// after checking Alipay's signature on it when the public key is configured.
func call(ctx context.Context, cfg Config, method string, biz map[string]any, notifyURL string, out any) error {
	p, err := cfg.params(method, biz, notifyURL, "", time.Now())
	if err != nil {
		return err
	}
	form := url.Values{}
	for k, v := range p {
		if v != "" {
			form.Set(k, v)
		}
	}
	res, err := withSafeTransport(httpclient.Form(form).Timeout(20*time.Second)).Post(ctx, cmp.Or(cfg.Gateway, defaultGateway))
	if err != nil {
		return fmt.Errorf("%w: %w", ErrNoAnswer, err)
	}
	if !res.Successful() {
		return fmt.Errorf("%w: http %d: %s", ErrNoAnswer, res.Status, strings.TrimSpace(res.Text()))
	}
	// RawMessage keeps the node's exact bytes, which is what Alipay signs.
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(res.Body, &envelope); err != nil {
		return fmt.Errorf("%w: %w", ErrNoAnswer, err)
	}
	node := envelope[strings.ReplaceAll(method, ".", "_")+"_response"]
	if node == nil {
		return fmt.Errorf("%w: no response node", ErrNoAnswer)
	}
	if cfg.AlipayPublicKey != "" {
		var sig string
		_ = json.Unmarshal(envelope["sign"], &sig)
		if sig == "" {
			return fmt.Errorf("%w: response is not signed", ErrNoAnswer)
		}
		if err := verify(cfg.AlipayPublicKey, string(node), sig); err != nil {
			return fmt.Errorf("%w: %w", ErrNoAnswer, err)
		}
	}
	var status struct {
		Code    string `json:"code"`
		Msg     string `json:"msg"`
		SubCode string `json:"sub_code"`
		SubMsg  string `json:"sub_msg"`
	}
	if err := json.Unmarshal(node, &status); err != nil {
		return fmt.Errorf("%w: %w", ErrNoAnswer, err)
	}
	if status.Code != "10000" {
		err := &APIError{Code: status.Code, SubCode: status.SubCode, Message: cmp.Or(status.SubMsg, status.Msg)}
		if status.Code == "20000" || strings.HasSuffix(status.SubCode, "SYSTEM_ERROR") {
			return fmt.Errorf("%w: %w", ErrNoAnswer, err)
		}
		return err
	}
	return json.Unmarshal(node, out)
}

// signContent is the sorted k=v&k=v string Alipay signs, without empty values.
func signContent(p map[string]string) string {
	keys := make([]string, 0, len(p))
	for k, v := range p {
		if v != "" && k != "sign" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = k + "=" + p[k]
	}
	return strings.Join(parts, "&")
}

func sign(privateKey, content string) (string, error) {
	key, err := ParsePrivateKey(privateKey)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(content))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(sig), nil
}

func verify(publicKey, content, signature string) error {
	pub, err := ParsePublicKey(publicKey)
	if err != nil {
		return err
	}
	raw, err := base64.StdEncoding.DecodeString(signature)
	if err != nil {
		return errors.New("alipay: signature mismatch")
	}
	sum := sha256.Sum256([]byte(content))
	if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, sum[:], raw); err != nil {
		return errors.New("alipay: signature mismatch")
	}
	return nil
}

// der returns the key bytes of a PEM block, or of the bare base64 Alipay's
// key tool prints.
func der(s string) ([]byte, error) {
	if block, _ := pem.Decode([]byte(s)); block != nil {
		return block.Bytes, nil
	}
	b, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(s), ""))
	if err != nil {
		return nil, errors.New("alipay: key is neither PEM nor base64")
	}
	return b, nil
}

// ParsePrivateKey reads a PKCS#8 or PKCS#1 RSA private key.
func ParsePrivateKey(s string) (*rsa.PrivateKey, error) {
	b, err := der(s)
	if err != nil {
		return nil, err
	}
	if k, err := x509.ParsePKCS8PrivateKey(b); err == nil {
		if rk, ok := k.(*rsa.PrivateKey); ok {
			return rk, nil
		}
		return nil, errors.New("alipay: private key is not RSA")
	}
	return x509.ParsePKCS1PrivateKey(b)
}

// ParsePublicKey reads an RSA public key (PKIX) or X.509 certificate.
func ParsePublicKey(s string) (*rsa.PublicKey, error) {
	b, err := der(s)
	if err != nil {
		return nil, err
	}
	var pub any
	if cert, err := x509.ParseCertificate(b); err == nil {
		pub = cert.PublicKey
	} else if pub, err = x509.ParsePKIXPublicKey(b); err != nil {
		return nil, err
	}
	rk, ok := pub.(*rsa.PublicKey)
	if !ok {
		return nil, errors.New("alipay: public key is not RSA")
	}
	return rk, nil
}
