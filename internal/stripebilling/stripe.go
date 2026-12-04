// Package stripebilling talks to Stripe Checkout / Portal / webhooks over HTTPS.
package stripebilling

import (
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/sha256"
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
)

type Config struct {
	SecretKey       string
	WebhookSecret   string
	PricePro        string
	PriceEnterprise string
	SuccessURL      string
	CancelURL       string
	// APIBase is Stripe's API root; tests and local mocks point it elsewhere.
	APIBase string
}

func FromEnv() Config {
	return Config{
		SecretKey:       strings.TrimSpace(os.Getenv("STRIPE_SECRET_KEY")),
		WebhookSecret:   strings.TrimSpace(os.Getenv("STRIPE_WEBHOOK_SECRET")),
		PricePro:        strings.TrimSpace(os.Getenv("STRIPE_PRICE_PRO")),
		PriceEnterprise: strings.TrimSpace(os.Getenv("STRIPE_PRICE_ENTERPRISE")),
		SuccessURL:      strings.TrimSpace(os.Getenv("STRIPE_SUCCESS_URL")),
		CancelURL:       strings.TrimSpace(os.Getenv("STRIPE_CANCEL_URL")),
		APIBase:         strings.TrimRight(cmp.Or(strings.TrimSpace(os.Getenv("STRIPE_API_BASE")), "https://api.stripe.com"), "/"),
	}
}

func (c Config) Enabled() bool {
	return c.SecretKey != "" && (c.PricePro != "" || c.PriceEnterprise != "")
}

// CustomerURL links to the customer in the Stripe dashboard, in test mode
// when the secret key is a test key.
func (c Config) CustomerURL(customerID string) string {
	base := "https://dashboard.stripe.com/"
	if strings.HasPrefix(c.SecretKey, "sk_test_") || strings.HasPrefix(c.SecretKey, "rk_test_") {
		base += "test/"
	}
	return base + "customers/" + url.PathEscape(customerID)
}

func (c Config) PriceForPlan(plan string) string {
	switch plan {
	case "pro":
		return c.PricePro
	case "enterprise":
		return c.PriceEnterprise
	default:
		return ""
	}
}

func (c Config) PlanForPrice(priceID string) string {
	switch priceID {
	case c.PricePro:
		return "pro"
	case c.PriceEnterprise:
		return "enterprise"
	default:
		return ""
	}
}

type Session struct {
	ID  string `json:"id"`
	URL string `json:"url"`
}

func CreateCheckout(ctx context.Context, cfg Config, customerID, priceID, clientRef, success, cancel string) (Session, error) {
	form := url.Values{}
	form.Set("mode", "subscription")
	form.Set("success_url", success)
	form.Set("cancel_url", cancel)
	form.Set("line_items[0][price]", priceID)
	form.Set("line_items[0][quantity]", "1")
	form.Set("client_reference_id", clientRef)
	// Metadata lets subscription webhooks find the tenant before checkout
	// has written stripe_customer_id (events can arrive out of order).
	form.Set("metadata[tenant_code]", clientRef)
	form.Set("subscription_data[metadata][tenant_code]", clientRef)
	if plan := cfg.PlanForPrice(priceID); plan != "" {
		form.Set("metadata[plan]", plan)
		form.Set("subscription_data[metadata][plan]", plan)
	}
	if customerID != "" {
		form.Set("customer", customerID)
	} else {
		form.Set("customer_creation", "always")
	}
	var out Session
	if err := postForm(ctx, cfg, "/v1/checkout/sessions", form, &out); err != nil {
		return Session{}, err
	}
	return out, nil
}

func CreatePortal(ctx context.Context, cfg Config, customerID, returnURL string) (Session, error) {
	form := url.Values{}
	form.Set("customer", customerID)
	form.Set("return_url", returnURL)
	var out Session
	if err := postForm(ctx, cfg, "/v1/billing_portal/sessions", form, &out); err != nil {
		return Session{}, err
	}
	return out, nil
}

func postForm(ctx context.Context, cfg Config, path string, form url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.APIBase+path, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.SetBasicAuth(cfg.SecretKey, "")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	client := &http.Client{Timeout: 20 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	if err != nil {
		return err
	}
	if res.StatusCode >= 300 {
		return fmt.Errorf("stripe: %s", strings.TrimSpace(string(body)))
	}
	return json.Unmarshal(body, out)
}

// Event is a minimal Stripe event envelope.
type Event struct {
	ID      string          `json:"id"`
	Type    string          `json:"type"`
	Created int64           `json:"created"`
	Data    json.RawMessage `json:"data"`
}

type eventData struct {
	Object json.RawMessage `json:"object"`
}

// VerifyAndParse checks the Stripe-Signature header and returns the event.
// During secret rotation Stripe may send multiple v1 signatures; any match passes.
func VerifyAndParse(secret string, payload []byte, header string) (Event, error) {
	if secret == "" {
		return Event{}, fmt.Errorf("webhook secret missing")
	}
	parts := strings.Split(header, ",")
	var ts string
	var sigs []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if strings.HasPrefix(p, "t=") {
			ts = strings.TrimPrefix(p, "t=")
		}
		if strings.HasPrefix(p, "v1=") {
			sigs = append(sigs, strings.TrimPrefix(p, "v1="))
		}
	}
	if ts == "" || len(sigs) == 0 {
		return Event{}, fmt.Errorf("invalid signature header")
	}
	sec, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return Event{}, err
	}
	if abs(time.Now().Unix()-sec) > 300 {
		return Event{}, fmt.Errorf("timestamp outside tolerance")
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(ts + "." + string(payload)))
	expected := hex.EncodeToString(mac.Sum(nil))
	matched := false
	for _, sig := range sigs {
		if hmac.Equal([]byte(expected), []byte(sig)) {
			matched = true
			break
		}
	}
	if !matched {
		return Event{}, fmt.Errorf("signature mismatch")
	}
	var ev Event
	if err := json.Unmarshal(payload, &ev); err != nil {
		return Event{}, err
	}
	return ev, nil
}

func Object(ev Event, out any) error {
	var data eventData
	if err := json.Unmarshal(ev.Data, &data); err != nil {
		return err
	}
	return json.Unmarshal(data.Object, out)
}

func abs(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}
