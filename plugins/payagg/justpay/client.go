package justpay

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"plugins/payagg"
)

// Config is an alias so callers can use justpay.Config or payagg.Config.
type Config = payagg.Config

// FromEnv reads JUSTPAY_* install-level defaults.
func FromEnv() Config {
	return Config{
		MerchantSn: strings.TrimSpace(os.Getenv("JUSTPAY_MERCHANT_SN")),
		APISecret:  strings.TrimSpace(os.Getenv("JUSTPAY_API_SECRET")),
		Gateway:    strings.TrimRight(strings.TrimSpace(os.Getenv("JUSTPAY_GATEWAY")), "/"),
	}
}

type apiResponse struct {
	ErrorCode string          `json:"errorCode"`
	Message   string          `json:"message"`
	Data      json.RawMessage `json:"data"`
}

// CreatePayin creates a JustPay collect order. Amount is in 厘 (1 unit = 1/10000).
func CreatePayin(ctx context.Context, cfg Config, params map[string]string) (map[string]string, error) {
	body := baseParams(cfg)
	for k, v := range params {
		if v != "" {
			body[k] = v
		}
	}
	body["sign"] = payagg.SignJustPay(body, cfg.APISecret)
	return postForm(ctx, cfg, "/api/v1/merchant/payin/create", body)
}

// PayinStatus queries a collect order by merchantTradeSn.
func PayinStatus(ctx context.Context, cfg Config, merchantTradeSn string) (map[string]string, error) {
	body := baseParams(cfg)
	body["merchantTradeSn"] = merchantTradeSn
	body["sign"] = payagg.SignJustPay(body, cfg.APISecret)
	return getForm(ctx, cfg, "/api/v1/merchant/payin/status", body)
}

// CreatePayout creates a JustPay payout. Amount is in 厘.
func CreatePayout(ctx context.Context, cfg Config, params map[string]string) (map[string]string, error) {
	body := baseParams(cfg)
	for k, v := range params {
		if v != "" {
			body[k] = v
		}
	}
	body["sign"] = payagg.SignJustPay(body, cfg.APISecret)
	return postForm(ctx, cfg, "/api/v1/merchant/payout/create", body)
}

// PayoutStatus queries a payout by merchantPaymentSn.
func PayoutStatus(ctx context.Context, cfg Config, merchantPaymentSn string) (map[string]string, error) {
	body := baseParams(cfg)
	body["merchantPaymentSn"] = merchantPaymentSn
	body["sign"] = payagg.SignJustPay(body, cfg.APISecret)
	return postForm(ctx, cfg, "/api/v1/merchant/payout/status", body)
}

// FetchBalance lists balances per currency.
func FetchBalance(ctx context.Context, cfg Config) ([]map[string]any, error) {
	body := baseParams(cfg)
	body["sign"] = payagg.SignJustPay(body, cfg.APISecret)
	raw, err := getRaw(ctx, cfg, "/api/v1/merchant/balance", body)
	if err != nil {
		return nil, err
	}
	var rows []map[string]any
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, err
	}
	return rows, nil
}

func baseParams(cfg Config) map[string]string {
	return map[string]string{
		"nonce":      nonce(),
		"timestamp":  strconv.FormatInt(time.Now().UnixMilli(), 10),
		"merchantSn": cfg.MerchantSn,
	}
}

func nonce() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func postForm(ctx context.Context, cfg Config, path string, form map[string]string) (map[string]string, error) {
	raw, err := do(ctx, cfg, http.MethodPost, path, form)
	if err != nil {
		return nil, err
	}
	return decodeObject(raw)
}

func getForm(ctx context.Context, cfg Config, path string, form map[string]string) (map[string]string, error) {
	raw, err := do(ctx, cfg, http.MethodGet, path, form)
	if err != nil {
		return nil, err
	}
	return decodeObject(raw)
}

func getRaw(ctx context.Context, cfg Config, path string, form map[string]string) (json.RawMessage, error) {
	return do(ctx, cfg, http.MethodGet, path, form)
}

// HTTPClient is used for channel API calls. Hosts/tests may replace it
// (e.g. with httpclienttest.Fake.Transport) without forking the driver.
var HTTPClient = &http.Client{Timeout: 20 * time.Second}

// SetHTTPClient sets the client used for JustPay API calls. Pass nil to restore the default.
func SetHTTPClient(c *http.Client) {
	if c == nil {
		HTTPClient = &http.Client{Timeout: 20 * time.Second}
		return
	}
	HTTPClient = c
}

func do(ctx context.Context, cfg Config, method, path string, form map[string]string) (json.RawMessage, error) {
	values := url.Values{}
	for k, v := range form {
		values.Set(k, v)
	}
	endpoint := strings.TrimRight(cfg.Gateway, "/") + path

	var req *http.Request
	var err error
	switch method {
	case http.MethodGet:
		req, err = http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"?"+values.Encode(), nil)
	default:
		req, err = http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(values.Encode()))
		if err == nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
	}
	if err != nil {
		return nil, err
	}

	res, err := HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, fmt.Errorf("justpay: http failed: %s", strings.TrimSpace(string(body)))
	}
	var out apiResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	if out.ErrorCode != "SUCCEED" {
		return nil, fmt.Errorf("justpay: %s: %s", out.ErrorCode, out.Message)
	}
	return out.Data, nil
}

func decodeObject(raw json.RawMessage) (map[string]string, error) {
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, err
	}
	out := make(map[string]string, len(obj))
	for k, v := range obj {
		out[k] = fmt.Sprint(v)
	}
	return out, nil
}
