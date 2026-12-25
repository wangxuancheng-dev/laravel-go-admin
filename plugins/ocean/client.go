package ocean

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// ErrNoAnswer means a request may have reached Ocean but its answer is
// unknown (a timeout, a gateway error), so an order it made may still pay.
var ErrNoAnswer = errors.New("ocean: no answer")

type apiResponse struct {
	ErrorCode string          `json:"errorCode"`
	Message   string          `json:"message"`
	Data      json.RawMessage `json:"data"`
}

// CreatePayin creates a collect order. Amount is in 厘 (1 unit = 1/10000).
func CreatePayin(ctx context.Context, cfg Config, params map[string]string) (map[string]string, error) {
	body := baseParams(cfg)
	for k, v := range params {
		if v != "" {
			body[k] = v
		}
	}
	body["sign"] = SignSortedMD5(body, cfg.APISecret)
	return postForm(ctx, cfg, "/api/v1/merchant/payin/create", body)
}

// PayinStatus queries a collect order by merchantTradeSn.
func PayinStatus(ctx context.Context, cfg Config, merchantTradeSn string) (map[string]string, error) {
	body := baseParams(cfg)
	body["merchantTradeSn"] = merchantTradeSn
	body["sign"] = SignSortedMD5(body, cfg.APISecret)
	return getForm(ctx, cfg, "/api/v1/merchant/payin/status", body)
}

// CreatePayout creates a payout. Amount is in 厘.
func CreatePayout(ctx context.Context, cfg Config, params map[string]string) (map[string]string, error) {
	body := baseParams(cfg)
	for k, v := range params {
		if v != "" {
			body[k] = v
		}
	}
	body["sign"] = SignSortedMD5(body, cfg.APISecret)
	return postForm(ctx, cfg, "/api/v1/merchant/payout/create", body)
}

// PayoutStatus queries a payout by merchantPaymentSn.
func PayoutStatus(ctx context.Context, cfg Config, merchantPaymentSn string) (map[string]string, error) {
	body := baseParams(cfg)
	body["merchantPaymentSn"] = merchantPaymentSn
	body["sign"] = SignSortedMD5(body, cfg.APISecret)
	return postForm(ctx, cfg, "/api/v1/merchant/payout/status", body)
}

// FetchBalance lists balances per currency.
func FetchBalance(ctx context.Context, cfg Config) ([]map[string]any, error) {
	body := baseParams(cfg)
	body["sign"] = SignSortedMD5(body, cfg.APISecret)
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

// HTTPClient is used for channel API calls. Hosts/tests may replace it.
var HTTPClient = &http.Client{Timeout: 20 * time.Second}

// SetHTTPClient sets the client used for Ocean API calls. Pass nil to restore the default.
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
		var dial *net.OpError
		if errors.As(err, &dial) && dial.Op == "dial" {
			return nil, err // never connected, so nothing was sent
		}
		return nil, fmt.Errorf("%w: %w", ErrNoAnswer, err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNoAnswer, err)
	}
	if res.StatusCode >= 500 || res.StatusCode == http.StatusRequestTimeout {
		return nil, fmt.Errorf("%w: http %d", ErrNoAnswer, res.StatusCode)
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, fmt.Errorf("ocean: http failed: %s", strings.TrimSpace(string(body)))
	}
	var out apiResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNoAnswer, err)
	}
	if out.ErrorCode != "SUCCEED" {
		return nil, fmt.Errorf("ocean: %s: %s", out.ErrorCode, out.Message)
	}
	return out.Data, nil
}

func decodeObject(raw json.RawMessage) (map[string]string, error) {
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNoAnswer, err)
	}
	out := make(map[string]string, len(obj))
	for k, v := range obj {
		out[k] = fmt.Sprint(v)
	}
	return out, nil
}
