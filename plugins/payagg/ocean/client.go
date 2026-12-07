// Package ocean talks to JustPay (海洋支付): collect, payout, query, balance.
package ocean

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/httpclient"

	"plugins/payagg"
)

// Config is read from OCEAN_* env (JustPay merchant credentials).
type Config struct {
	MerchantSn string
	APISecret  string
	Gateway    string // e.g. https://api.example.com
}

func FromEnv() Config {
	return Config{
		MerchantSn: strings.TrimSpace(os.Getenv("OCEAN_MERCHANT_SN")),
		APISecret:  strings.TrimSpace(os.Getenv("OCEAN_API_SECRET")),
		Gateway:    strings.TrimRight(strings.TrimSpace(os.Getenv("OCEAN_GATEWAY")), "/"),
	}
}

func (c Config) Enabled() bool {
	return c.MerchantSn != "" && c.APISecret != "" && c.Gateway != ""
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

// Balance lists balances per currency.
func Balance(ctx context.Context, cfg Config) ([]map[string]any, error) {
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
	raw, err := do(ctx, cfg, "POST", path, form)
	if err != nil {
		return nil, err
	}
	return decodeObject(raw)
}

func getForm(ctx context.Context, cfg Config, path string, form map[string]string) (map[string]string, error) {
	raw, err := do(ctx, cfg, "GET", path, form)
	if err != nil {
		return nil, err
	}
	return decodeObject(raw)
}

func getRaw(ctx context.Context, cfg Config, path string, form map[string]string) (json.RawMessage, error) {
	return do(ctx, cfg, "GET", path, form)
}

func do(ctx context.Context, cfg Config, method, path string, form map[string]string) (json.RawMessage, error) {
	values := url.Values{}
	for k, v := range form {
		values.Set(k, v)
	}
	endpoint := cfg.Gateway + path
	var res *httpclient.Response
	var err error
	switch method {
	case "GET":
		res, err = httpclient.Query(values).Timeout(20*time.Second).Get(ctx, endpoint)
	default:
		res, err = httpclient.Form(values).Timeout(20*time.Second).Post(ctx, endpoint)
	}
	if err != nil {
		return nil, err
	}
	if !res.Successful() {
		return nil, fmt.Errorf("ocean: http failed: %s", strings.TrimSpace(res.Text()))
	}
	var out apiResponse
	if err := json.Unmarshal(res.Body, &out); err != nil {
		return nil, err
	}
	if out.ErrorCode != "SUCCEED" {
		return nil, fmt.Errorf("ocean: %s: %s", out.ErrorCode, out.Message)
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
