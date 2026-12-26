package wechatpay

import (
	"cmp"
	"context"
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/httpclient"
)

// RoundTripper, when set by the host app, wraps outbound API calls so private
// and metadata targets can be refused at dial time.
var RoundTripper http.RoundTripper

const (
	MethodNative = "native"
	MethodJSAPI  = "jsapi"
	MethodH5     = "h5"
)

// Config is one WeChat Pay merchant. Credentials come from a payment
// credential the app maps onto WithParams.
type Config struct {
	AppID    string
	MchID    string
	SerialNo string
	// PrivateKey is the merchant API certificate key, PEM.
	PrivateKey string
	APIV3Key   string
	// PlatformPublicKey verifies notifications (WeChat's public key or
	// platform certificate, PEM); PlatformPublicKeyID is its serial / key ID.
	PlatformPublicKey   string
	PlatformPublicKeyID string
	NotifyURL           string
	// TradeType is the default order type: native, jsapi or h5.
	TradeType string
	// APIBase is the API root; tests and local mocks point it elsewhere.
	APIBase string
}

const defaultAPIBase = "https://api.mch.weixin.qq.com"

// DefaultConfig returns non-secret WeChat Pay defaults.
func DefaultConfig() Config {
	return Config{
		TradeType: MethodNative,
		APIBase:   defaultAPIBase,
	}
}

// FromEnv is an alias of DefaultConfig. Merchant secrets live in admin
// payment credentials, not environment variables.
func FromEnv() Config { return DefaultConfig() }

func normalizePEM(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(s, `\n`, "\n"))
}

// WithParams overlays a credential's fields (app_id, mch_id, serial_no,
// private_key, api_v3_key, platform_public_key, platform_public_key_id,
// trade_type, api_base) onto c.
func (c Config) WithParams(p map[string]string) Config {
	set := func(dst *string, key string, isPEM bool) {
		if v := strings.TrimSpace(p[key]); v != "" {
			if isPEM {
				v = normalizePEM(v)
			}
			*dst = v
		}
	}
	set(&c.AppID, "app_id", false)
	set(&c.MchID, "mch_id", false)
	set(&c.SerialNo, "serial_no", false)
	set(&c.PrivateKey, "private_key", true)
	set(&c.APIV3Key, "api_v3_key", false)
	set(&c.PlatformPublicKey, "platform_public_key", true)
	set(&c.PlatformPublicKeyID, "platform_public_key_id", false)
	set(&c.TradeType, "trade_type", false)
	set(&c.APIBase, "api_base", false)
	c.APIBase = strings.TrimRight(c.APIBase, "/")
	if c.APIBase == "" {
		c.APIBase = defaultAPIBase
	}
	if c.TradeType == "" {
		c.TradeType = MethodNative
	}
	return c
}

// Enabled reports whether the merchant can create orders.
func (c Config) Enabled() bool {
	return c.AppID != "" && c.MchID != "" && c.SerialNo != "" && c.PrivateKey != "" && c.APIV3Key != ""
}

// OutTradeNo is the merchant order number for payment id, at most 32
// characters for ids of up to 10 digits. Tenants on one merchant account reuse ids, and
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

// Order is one charge in the currency's minor unit (fen).
type Order struct {
	OutTradeNo  string
	Description string
	NotifyURL   string
	Amount      int64
	Currency    string
	Attach      string
	// Method is native, jsapi or h5 (default: the config's TradeType).
	Method string
	// OpenID is the payer's openid for JSAPI.
	OpenID string
	// ClientIP is the payer's IP for H5.
	ClientIP string
	// ReturnURL is where H5 sends the browser back.
	ReturnURL string
}

// Charge tells the page how to collect: CodeURL for native (render as a QR),
// H5URL to redirect to, or JSAPI params for WeixinJSBridge.
type Charge struct {
	Method   string
	CodeURL  string
	H5URL    string
	PrepayID string
	JSAPI    map[string]string
}

// NormalizeMethod maps a product's pay method onto native, jsapi or h5.
func NormalizeMethod(m string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(m)) {
	case "", "native", "qr", "qrcode":
		return MethodNative, nil
	case "jsapi", "mp", "miniprogram":
		return MethodJSAPI, nil
	case "h5", "wap":
		return MethodH5, nil
	}
	return "", fmt.Errorf("wechatpay: unknown pay method %q", m)
}

// CreateOrder places the order and returns what the payer needs to pay.
func CreateOrder(ctx context.Context, cfg Config, in Order) (Charge, error) {
	if !cfg.Enabled() {
		return Charge{}, errors.New("wechatpay: merchant credentials missing")
	}
	method, err := NormalizeMethod(cmp.Or(in.Method, cfg.TradeType))
	if err != nil {
		return Charge{}, err
	}
	if in.NotifyURL == "" {
		return Charge{}, errors.New("wechatpay: notify url required")
	}
	currency := strings.ToUpper(cmp.Or(in.Currency, "CNY"))
	body := map[string]any{
		"appid":        cfg.AppID,
		"mchid":        cfg.MchID,
		"description":  in.Description,
		"out_trade_no": in.OutTradeNo,
		"notify_url":   in.NotifyURL,
		"amount":       map[string]any{"total": in.Amount, "currency": currency},
	}
	if in.Attach != "" {
		body["attach"] = in.Attach
	}
	switch method {
	case MethodJSAPI:
		if in.OpenID == "" {
			return Charge{}, errors.New("wechatpay: jsapi needs the payer openid")
		}
		body["payer"] = map[string]any{"openid": in.OpenID}
	case MethodH5:
		body["scene_info"] = map[string]any{
			"payer_client_ip": cmp.Or(in.ClientIP, "127.0.0.1"),
			"h5_info":         map[string]any{"type": "Wap"},
		}
	}
	var out struct {
		CodeURL  string `json:"code_url"`
		H5URL    string `json:"h5_url"`
		PrepayID string `json:"prepay_id"`
	}
	if err := call(ctx, cfg, http.MethodPost, "/v3/pay/transactions/"+method, body, &out); err != nil {
		return Charge{}, err
	}
	charge := Charge{Method: method, CodeURL: out.CodeURL, H5URL: out.H5URL, PrepayID: out.PrepayID}
	switch method {
	case MethodNative:
		if out.CodeURL == "" {
			return Charge{}, errors.New("wechatpay: no code_url in response")
		}
	case MethodH5:
		if out.H5URL == "" {
			return Charge{}, errors.New("wechatpay: no h5_url in response")
		}
		if in.ReturnURL != "" {
			charge.H5URL += "&redirect_url=" + url.QueryEscape(in.ReturnURL)
		}
	case MethodJSAPI:
		if out.PrepayID == "" {
			return Charge{}, errors.New("wechatpay: no prepay_id in response")
		}
		params, err := cfg.jsapiParams(out.PrepayID, time.Now())
		if err != nil {
			return Charge{}, err
		}
		charge.JSAPI = params
	}
	return charge, nil
}

// jsapiParams are the arguments WeixinJSBridge's getBrandWCPayRequest takes.
func (c Config) jsapiParams(prepayID string, now time.Time) (map[string]string, error) {
	ts := strconv.FormatInt(now.Unix(), 10)
	nonce := randomNonce()
	pkg := "prepay_id=" + prepayID
	sig, err := c.sign(c.AppID + "\n" + ts + "\n" + nonce + "\n" + pkg + "\n")
	if err != nil {
		return nil, err
	}
	return map[string]string{
		"appId": c.AppID, "timeStamp": ts, "nonceStr": nonce,
		"package": pkg, "signType": "RSA", "paySign": sig,
	}, nil
}

// Transaction is a WeChat order as the query API and notifications report it.
type Transaction struct {
	AppID         string `json:"appid"`
	MchID         string `json:"mchid"`
	OutTradeNo    string `json:"out_trade_no"`
	TransactionID string `json:"transaction_id"`
	TradeState    string `json:"trade_state"`
	Attach        string `json:"attach"`
	Amount        struct {
		Total      int64  `json:"total"`
		PayerTotal int64  `json:"payer_total"`
		Currency   string `json:"currency"`
	} `json:"amount"`
}

// Status maps trade_state onto the payment core's paid / failed / pending.
func (t Transaction) Status() string {
	switch t.TradeState {
	case "SUCCESS":
		return "paid"
	case "CLOSED", "REVOKED", "PAYERROR":
		return "failed"
	}
	return "pending"
}

// QueryOrder looks an order up by merchant order number.
func QueryOrder(ctx context.Context, cfg Config, outTradeNo string) (Transaction, error) {
	if !cfg.Enabled() {
		return Transaction{}, errors.New("wechatpay: merchant credentials missing")
	}
	path := "/v3/pay/transactions/out-trade-no/" + url.PathEscape(outTradeNo) + "?mchid=" + url.QueryEscape(cfg.MchID)
	var out Transaction
	if err := call(ctx, cfg, http.MethodGet, path, nil, &out); err != nil {
		return Transaction{}, err
	}
	return out, nil
}

// RefundRequest returns Amount of an order that was paid Total, both in fen.
type RefundRequest struct {
	OutTradeNo string
	// OutRefundNo is the merchant refund number; WeChat treats a repeat as the
	// same refund, so retrying with it is safe.
	OutRefundNo string
	Amount      int64
	Total       int64
	Currency    string
	Reason      string
}

// RefundNo is the merchant refund number for a refund of the order outTradeNo.
// The order number carries the time suffix, so tenants never collide.
func RefundNo(refundID int64, outTradeNo string) string {
	return "R" + strconv.FormatInt(refundID, 10) + "-" + outTradeNo
}

// RefundResult is WeChat's accept of a refund.
type RefundResult struct {
	RefundID    string `json:"refund_id"`
	OutRefundNo string `json:"out_refund_no"`
	// State is WeChat's status: SUCCESS, PROCESSING, CLOSED or ABNORMAL.
	State string `json:"status"`
}

// Status maps the refund state onto the payment core's refunded / pending.
func (r RefundResult) Status() string {
	if r.State == "SUCCESS" {
		return "refunded"
	}
	return "pending"
}

// Refund asks WeChat to return money for a paid order. A refund that is
// already closed or abnormal is an error; one still processing is pending.
func Refund(ctx context.Context, cfg Config, in RefundRequest) (RefundResult, error) {
	if !cfg.Enabled() {
		return RefundResult{}, errors.New("wechatpay: merchant credentials missing")
	}
	if in.OutTradeNo == "" || in.OutRefundNo == "" {
		return RefundResult{}, errors.New("wechatpay: order and refund numbers required")
	}
	if in.Amount <= 0 || in.Total < in.Amount {
		return RefundResult{}, fmt.Errorf("wechatpay: cannot refund %d of %d", in.Amount, in.Total)
	}
	body := map[string]any{
		"out_trade_no":  in.OutTradeNo,
		"out_refund_no": in.OutRefundNo,
		"amount": map[string]any{
			"refund":   in.Amount,
			"total":    in.Total,
			"currency": strings.ToUpper(cmp.Or(in.Currency, "CNY")),
		},
	}
	if in.Reason != "" {
		body["reason"] = in.Reason
	}
	var out RefundResult
	if err := call(ctx, cfg, http.MethodPost, "/v3/refund/domestic/refunds", body, &out); err != nil {
		return RefundResult{}, err
	}
	if out.State == "CLOSED" || out.State == "ABNORMAL" {
		return RefundResult{}, fmt.Errorf("wechatpay: refund %s", strings.ToLower(out.State))
	}
	return out, nil
}

// APIError is an error answer from WeChat, such as NO_STATEMENT_EXIST.
type APIError struct {
	Code, Message string
}

func (e *APIError) Error() string { return "wechatpay: " + e.Code + ": " + e.Message }

// ErrNoAnswer means a request may have reached WeChat but its outcome is
// unknown (a timeout, a server error).
var ErrNoAnswer = errors.New("wechatpay: no answer")

func call(ctx context.Context, cfg Config, method, path string, body any, out any) error {
	var raw []byte
	if body != nil {
		var err error
		if raw, err = json.Marshal(body); err != nil {
			return err
		}
	}
	res, err := send(ctx, cfg, method, cfg.APIBase+path, path, raw)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(res.Body, out); err != nil {
		return fmt.Errorf("%w: %w", ErrNoAnswer, err)
	}
	return nil
}

// send signs and sends one request. path is the request target (with query)
// the signature covers, which endpoint carries as a full URL.
func send(ctx context.Context, cfg Config, method, endpoint, path string, raw []byte) (*httpclient.Response, error) {
	auth, err := cfg.authorization(method, path, raw, time.Now())
	if err != nil {
		return nil, err
	}
	client := httpclient.Header("Authorization", auth).
		Header("Accept", "application/json").
		UserAgent("laravel-go-admin/wechatpay").
		Timeout(20 * time.Second)
	if RoundTripper != nil {
		client = client.Transport(RoundTripper)
	}
	var res *httpclient.Response
	if method == http.MethodGet {
		res, err = client.Get(ctx, endpoint)
	} else {
		res, err = client.Body(raw, "application/json").Post(ctx, endpoint)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNoAnswer, err)
	}
	if !res.Successful() {
		var fail struct{ Code, Message string }
		if json.Unmarshal(res.Body, &fail) == nil && fail.Code != "" {
			err = &APIError{Code: fail.Code, Message: fail.Message}
		} else {
			err = fmt.Errorf("wechatpay: http %d: %s", res.Status, strings.TrimSpace(res.Text()))
		}
		if res.Status >= 500 || res.Status == http.StatusTooManyRequests {
			err = fmt.Errorf("%w: %w", ErrNoAnswer, err)
		}
		return nil, err
	}
	return res, nil
}

// authorization builds the WECHATPAY2-SHA256-RSA2048 header for a request.
func (c Config) authorization(method, path string, body []byte, now time.Time) (string, error) {
	ts := strconv.FormatInt(now.Unix(), 10)
	nonce := randomNonce()
	sig, err := c.sign(method + "\n" + path + "\n" + ts + "\n" + nonce + "\n" + string(body) + "\n")
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(`WECHATPAY2-SHA256-RSA2048 mchid="%s",nonce_str="%s",signature="%s",timestamp="%s",serial_no="%s"`,
		c.MchID, nonce, sig, ts, c.SerialNo), nil
}

func (c Config) sign(message string) (string, error) {
	key, err := ParsePrivateKey(c.PrivateKey)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(message))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(sig), nil
}

func randomNonce() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// ParsePrivateKey reads a PKCS#8 or PKCS#1 RSA private key in PEM.
func ParsePrivateKey(p string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(p))
	if block == nil {
		return nil, errors.New("wechatpay: private key is not PEM")
	}
	if k, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		if rk, ok := k.(*rsa.PrivateKey); ok {
			return rk, nil
		}
		return nil, errors.New("wechatpay: private key is not RSA")
	}
	return x509.ParsePKCS1PrivateKey(block.Bytes)
}

// ParsePublicKey reads an RSA public key or X.509 certificate in PEM.
func ParsePublicKey(p string) (*rsa.PublicKey, error) {
	block, _ := pem.Decode([]byte(p))
	if block == nil {
		return nil, errors.New("wechatpay: public key is not PEM")
	}
	var pub any
	if cert, err := x509.ParseCertificate(block.Bytes); err == nil {
		pub = cert.PublicKey
	} else if pub, err = x509.ParsePKIXPublicKey(block.Bytes); err != nil {
		return nil, err
	}
	rk, ok := pub.(*rsa.PublicKey)
	if !ok {
		return nil, errors.New("wechatpay: public key is not RSA")
	}
	return rk, nil
}

// Event is a verified notification: its event_type (TRANSACTION.SUCCESS,
// REFUND.SUCCESS, …) and the resource decrypted with the APIv3 key.
type Event struct {
	Type  string
	plain []byte
}

// Transaction reads the resource of a payment notification.
func (e Event) Transaction() (Transaction, error) {
	var tx Transaction
	err := json.Unmarshal(e.plain, &tx)
	return tx, err
}

// Refund reads the resource of a refund notification.
func (e Event) Refund() (RefundNotice, error) {
	var n RefundNotice
	err := json.Unmarshal(e.plain, &n)
	return n, err
}

// IsRefund reports whether the event is a REFUND.* notification.
func (e Event) IsRefund() bool { return strings.HasPrefix(e.Type, "REFUND.") }

// RefundNotice is the resource a refund notification carries. Amounts are in fen.
type RefundNotice struct {
	MchID         string `json:"mchid"`
	OutTradeNo    string `json:"out_trade_no"`
	TransactionID string `json:"transaction_id"`
	OutRefundNo   string `json:"out_refund_no"`
	RefundID      string `json:"refund_id"`
	// State is SUCCESS, CLOSED or ABNORMAL.
	State  string `json:"refund_status"`
	Amount struct {
		Total       int64 `json:"total"`
		Refund      int64 `json:"refund"`
		PayerTotal  int64 `json:"payer_total"`
		PayerRefund int64 `json:"payer_refund"`
	} `json:"amount"`
}

// Status maps the refund state onto the payment core's refunded / failed /
// pending. ABNORMAL needs the merchant to act (the money could not reach the
// payer's card), so it is not a final success.
func (n RefundNotice) Status() string {
	switch n.State {
	case "SUCCESS":
		return "refunded"
	case "CLOSED", "ABNORMAL":
		return "failed"
	}
	return "pending"
}

// VerifyNotify checks a payment notification's signature against the platform
// public key, then decrypts the transaction it carries with the APIv3 key.
func VerifyNotify(cfg Config, header http.Header, body []byte) (Transaction, error) {
	event, err := VerifyEvent(cfg, header, body)
	if err != nil {
		return Transaction{}, err
	}
	return event.Transaction()
}

// VerifyEvent checks any notification's signature against the platform public
// key, then decrypts the resource it carries with the APIv3 key.
func VerifyEvent(cfg Config, header http.Header, body []byte) (Event, error) {
	if cfg.PlatformPublicKey == "" || len(cfg.APIV3Key) != 32 {
		return Event{}, errors.New("wechatpay: notify credentials missing")
	}
	ts := header.Get("Wechatpay-Timestamp")
	nonce := header.Get("Wechatpay-Nonce")
	sig := header.Get("Wechatpay-Signature")
	serial := header.Get("Wechatpay-Serial")
	if ts == "" || nonce == "" || sig == "" {
		return Event{}, errors.New("wechatpay: missing signature headers")
	}
	if cfg.PlatformPublicKeyID != "" && !strings.EqualFold(serial, cfg.PlatformPublicKeyID) {
		return Event{}, errors.New("wechatpay: unknown platform key serial")
	}
	sec, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return Event{}, err
	}
	// Wall clock: the timestamp is real time, not the app clock tests may freeze.
	if d := time.Now().Unix() - sec; d > 300 || d < -300 {
		return Event{}, errors.New("wechatpay: timestamp outside tolerance")
	}
	pub, err := ParsePublicKey(cfg.PlatformPublicKey)
	if err != nil {
		return Event{}, err
	}
	raw, err := base64.StdEncoding.DecodeString(sig)
	if err != nil {
		return Event{}, err
	}
	sum := sha256.Sum256([]byte(ts + "\n" + nonce + "\n" + string(body) + "\n"))
	if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, sum[:], raw); err != nil {
		return Event{}, errors.New("wechatpay: signature mismatch")
	}

	var envelope struct {
		EventType string `json:"event_type"`
		Resource  struct {
			Algorithm      string `json:"algorithm"`
			Ciphertext     string `json:"ciphertext"`
			AssociatedData string `json:"associated_data"`
			Nonce          string `json:"nonce"`
		} `json:"resource"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return Event{}, err
	}
	res := envelope.Resource
	if res.Algorithm != "AEAD_AES_256_GCM" {
		return Event{}, fmt.Errorf("wechatpay: unsupported algorithm %q", res.Algorithm)
	}
	plain, err := decrypt(cfg.APIV3Key, res.Nonce, res.AssociatedData, res.Ciphertext)
	if err != nil {
		return Event{}, err
	}
	return Event{Type: envelope.EventType, plain: plain}, nil
}
func decrypt(key, nonce, associated, ciphertext string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher([]byte(key))
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	plain, err := gcm.Open(nil, []byte(nonce), raw, []byte(associated))
	if err != nil {
		return nil, errors.New("wechatpay: cannot decrypt notification")
	}
	return plain, nil
}
