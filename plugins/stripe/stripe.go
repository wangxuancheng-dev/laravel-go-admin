// Package stripe talks to Stripe Checkout / Portal / webhooks over HTTPS.
package stripe

import (
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/httpclient"
)

type Config struct {
	SecretKey     string
	WebhookSecret string
	SuccessURL    string
	CancelURL     string
	// APIBase is Stripe's API root; tests and local mocks point it elsewhere.
	APIBase string
	// AutomaticTax has Checkout calculate and collect tax (STRIPE_AUTOMATIC_TAX);
	// it needs Stripe Tax set up in the dashboard.
	AutomaticTax bool
}

func FromEnv() Config {
	tax, _ := strconv.ParseBool(strings.TrimSpace(os.Getenv("STRIPE_AUTOMATIC_TAX")))
	return Config{
		AutomaticTax:  tax,
		SecretKey:     strings.TrimSpace(os.Getenv("STRIPE_SECRET_KEY")),
		WebhookSecret: strings.TrimSpace(os.Getenv("STRIPE_WEBHOOK_SECRET")),
		SuccessURL:    strings.TrimSpace(os.Getenv("STRIPE_SUCCESS_URL")),
		CancelURL:     strings.TrimSpace(os.Getenv("STRIPE_CANCEL_URL")),
		APIBase:       strings.TrimRight(cmp.Or(strings.TrimSpace(os.Getenv("STRIPE_API_BASE")), "https://api.stripe.com"), "/"),
	}
}

// Enabled reports whether Stripe is set up; each plan sold through it
// carries its own price.
func (c Config) Enabled() bool {
	return c.SecretKey != ""
}

// dashboardBase is the Stripe Dashboard root, with /test/ when the secret
// key is a test key (sk_test… / rk_test…).
func (c Config) dashboardBase() string {
	base := "https://dashboard.stripe.com/"
	if strings.HasPrefix(c.SecretKey, "sk_test") || strings.HasPrefix(c.SecretKey, "rk_test") {
		base += "test/"
	}
	return base
}

// CustomerURL links to the customer in the Stripe dashboard, in test mode
// when the secret key is a test key.
func (c Config) CustomerURL(customerID string) string {
	return c.dashboardBase() + "customers/" + url.PathEscape(customerID)
}

// PricesURL links to the Prices list in the Stripe dashboard so operators
// can create catalog prices for plans and add-ons. Empty when Stripe is off.
func (c Config) PricesURL() string {
	if !c.Enabled() {
		return ""
	}
	return c.dashboardBase() + "prices"
}

type Session struct {
	ID  string `json:"id"`
	URL string `json:"url"`
}

// Addon is an extra price billed on the same subscription as the plan.
type Addon struct {
	Slug    string
	PriceID string
}

// Checkout is a subscription to Plan billed at PriceID, plus one line per add-on.
type Checkout struct {
	CustomerID string
	Plan       string
	PriceID    string
	Addons     []Addon
	ClientRef  string
	// PaymentID, when non-empty, is stored in session metadata so the webhook
	// can mark the app's payment row paid.
	PaymentID  string
	SuccessURL string
	CancelURL  string
}

// CreateCheckout starts the subscription described by in.
func CreateCheckout(ctx context.Context, cfg Config, in Checkout) (Session, error) {
	form := url.Values{}
	form.Set("mode", "subscription")
	form.Set("success_url", in.SuccessURL)
	form.Set("cancel_url", in.CancelURL)
	form.Set("line_items[0][price]", in.PriceID)
	form.Set("line_items[0][quantity]", "1")
	slugs := make([]string, 0, len(in.Addons))
	for i, addon := range in.Addons {
		form.Set(fmt.Sprintf("line_items[%d][price]", i+1), addon.PriceID)
		form.Set(fmt.Sprintf("line_items[%d][quantity]", i+1), "1")
		slugs = append(slugs, addon.Slug)
	}
	form.Set("client_reference_id", in.ClientRef)
	// Metadata lets subscription webhooks find the tenant before checkout
	// has written stripe_customer_id (events can arrive out of order).
	form.Set("metadata[tenant_code]", in.ClientRef)
	form.Set("subscription_data[metadata][tenant_code]", in.ClientRef)
	form.Set("metadata[plan]", in.Plan)
	form.Set("subscription_data[metadata][plan]", in.Plan)
	if len(slugs) > 0 {
		addons := strings.Join(slugs, ",")
		form.Set("metadata[addons]", addons)
		form.Set("subscription_data[metadata][addons]", addons)
	}
	if in.PaymentID != "" {
		form.Set("metadata[payment_id]", in.PaymentID)
	}
	if in.CustomerID != "" {
		form.Set("customer", in.CustomerID)
	} else {
		form.Set("customer_creation", "always")
	}
	if cfg.AutomaticTax {
		form.Set("automatic_tax[enabled]", "true")
		// Stripe only accepts customer_update for an existing customer; a new
		// one gives their address at checkout.
		if in.CustomerID != "" {
			form.Set("customer_update[address]", "auto")
		}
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

// Invoice is the part of a Stripe invoice the billing page shows.
type Invoice struct {
	ID               string `json:"id"`
	Number           string `json:"number"`
	Status           string `json:"status"`
	Currency         string `json:"currency"`
	AmountDue        int64  `json:"amount_due"`
	AmountPaid       int64  `json:"amount_paid"`
	Total            int64  `json:"total"`
	Created          int64  `json:"created"`
	HostedInvoiceURL string `json:"hosted_invoice_url"`
	InvoicePDF       string `json:"invoice_pdf"`
}

// ListInvoices returns the customer's most recent invoices, newest first.
func ListInvoices(ctx context.Context, cfg Config, customerID string) ([]Invoice, error) {
	query := url.Values{}
	query.Set("customer", customerID)
	query.Set("limit", "24")
	var out struct {
		Data []Invoice `json:"data"`
	}
	if err := get(ctx, cfg, "/v1/invoices", query, &out); err != nil {
		return nil, err
	}
	return out.Data, nil
}

// Price is a recurring Stripe price for plan / add-on selects.
type Price struct {
	ID          string `json:"id"`
	Currency    string `json:"currency"`
	UnitAmount  int64  `json:"unit_amount"`
	Nickname    string `json:"nickname"`
	ProductName string `json:"product_name"`
	Interval    string `json:"interval"`
}

type priceObject struct {
	ID         string `json:"id"`
	Currency   string `json:"currency"`
	UnitAmount int64  `json:"unit_amount"`
	Nickname   string `json:"nickname"`
	Recurring  *struct {
		Interval string `json:"interval"`
	} `json:"recurring"`
	// Product is expanded to an object when expand[]=data.product (or product).
	Product json.RawMessage `json:"product"`
}

func (p priceObject) toPrice() Price {
	out := Price{
		ID: p.ID, Currency: p.Currency, UnitAmount: p.UnitAmount, Nickname: p.Nickname,
	}
	if p.Recurring != nil {
		out.Interval = p.Recurring.Interval
	}
	var product struct {
		Name string `json:"name"`
	}
	if len(p.Product) > 0 && p.Product[0] == '{' {
		_ = json.Unmarshal(p.Product, &product)
		out.ProductName = product.Name
	}
	return out
}

// ListPrices returns active recurring prices, newest first (up to 100).
func ListPrices(ctx context.Context, cfg Config) ([]Price, error) {
	query := url.Values{}
	query.Set("active", "true")
	query.Set("type", "recurring")
	query.Set("limit", "100")
	query.Add("expand[]", "data.product")
	var out struct {
		Data []priceObject `json:"data"`
	}
	if err := get(ctx, cfg, "/v1/prices", query, &out); err != nil {
		return nil, err
	}
	prices := make([]Price, 0, len(out.Data))
	for _, row := range out.Data {
		prices = append(prices, row.toPrice())
	}
	return prices, nil
}

// GetPrice fetches one price by ID (active or not).
func GetPrice(ctx context.Context, cfg Config, id string) (Price, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return Price{}, fmt.Errorf("stripe: price id required")
	}
	query := url.Values{}
	query.Add("expand[]", "product")
	var out priceObject
	if err := get(ctx, cfg, "/v1/prices/"+url.PathEscape(id), query, &out); err != nil {
		return Price{}, err
	}
	return out.toPrice(), nil
}

func get(ctx context.Context, cfg Config, path string, query url.Values, out any) error {
	res, err := httpclient.BasicAuth(cfg.SecretKey, "").
		Query(query).
		Timeout(20*time.Second).
		Get(ctx, cfg.APIBase+path)
	if err != nil {
		return err
	}
	if !res.Successful() {
		return fmt.Errorf("stripe: %s", strings.TrimSpace(res.Text()))
	}
	return json.Unmarshal(res.Body, out)
}

func postForm(ctx context.Context, cfg Config, path string, form url.Values, out any) error {
	res, err := httpclient.BasicAuth(cfg.SecretKey, "").
		Form(form).
		Timeout(20*time.Second).
		Post(ctx, cfg.APIBase+path)
	if err != nil {
		return err
	}
	if !res.Successful() {
		return fmt.Errorf("stripe: %s", strings.TrimSpace(res.Text()))
	}
	return json.Unmarshal(res.Body, out)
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
	// Wall clock: Stripe's t= is real time, not the app clock tests may freeze.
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
