package paypal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-pay/gopay"
	pp "github.com/go-pay/gopay/paypal"
	"github.com/go-pay/gopay/pkg/xhttp"
)

// RoundTripper, when set by the host app, wraps outbound PayPal API calls so
// private and metadata targets are refused at dial time.
var RoundTripper http.RoundTripper

// CollectRequest starts a PayPal order (CAPTURE intent).
type CollectRequest struct {
	ID          int64
	Amount      int64 // minor units (cents when AmountScale=100)
	Currency    string
	SuccessURL  string
	CancelURL   string
	Description string
	BrandName   string
}

// CollectResult is checkout output for the host.
type CollectResult struct {
	ProviderRef string
	Kind        string // redirect
	URL         string
	Raw         map[string]string
}

// QueryRequest looks up an order by PayPal order id.
type QueryRequest struct {
	ProviderRef string
}

// QueryResult is the channel's view of an order.
type QueryResult struct {
	ProviderRef string
	Status      string // paid, failed, pending
	Amount      int64
	Currency    string
	PaidAmount  int64
	CaptureID   string
	Raw         map[string]string
}

// RefundRequest refunds a capture.
type RefundRequest struct {
	CaptureID string
	RefundID  int64
	Amount    int64
	Currency  string
	Reason    string
}

// RefundResult is the channel's accept of a refund.
type RefundResult struct {
	ProviderRef string
	Status      string // refunded or pending
	Raw         map[string]string
}

// NotifyUpdate is one paid/failed transition the host should apply.
type NotifyUpdate struct {
	PaymentID   int64
	ProviderRef string
	Status      string
	PaidAmount  int64
	CaptureID   string
	Metadata    map[string]string
}

// NotifyResult is a verified webhook payload.
type NotifyResult struct {
	Updates      []NotifyUpdate
	ResponseBody string
}

// Collect creates a CAPTURE order and returns the buyer approve URL.
func Collect(ctx context.Context, cfg Config, req CollectRequest) (CollectResult, error) {
	if !cfg.Enabled() {
		return CollectResult{}, fmt.Errorf("paypal: client credentials required")
	}
	client, err := newClient(cfg)
	if err != nil {
		return CollectResult{}, err
	}

	currency := strings.ToUpper(strings.TrimSpace(req.Currency))
	if currency == "" {
		currency = "USD"
	}
	customID := merchantCustomID(req.ID, time.Now())
	bm := make(gopay.BodyMap)
	bm.Set("intent", "CAPTURE").
		Set("purchase_units", []*pp.PurchaseUnit{{
			ReferenceId: customID,
			CustomId:    customID,
			Description: req.Description,
			Amount: &pp.Amount{
				CurrencyCode: currency,
				Value:        FormatAmount(req.Amount, AmountScale),
			},
		}}).
		SetBodyMap("application_context", func(b gopay.BodyMap) {
			if req.BrandName != "" {
				b.Set("brand_name", req.BrandName)
			}
			b.Set("user_action", "PAY_NOW")
			if req.SuccessURL != "" {
				b.Set("return_url", req.SuccessURL)
			}
			if req.CancelURL != "" {
				b.Set("cancel_url", req.CancelURL)
			}
		})

	rsp, err := client.CreateOrder(ctx, bm)
	if err != nil {
		return CollectResult{}, err
	}
	if rsp.Code != pp.Success || rsp.Response == nil {
		return CollectResult{}, fmt.Errorf("paypal: create order failed: %s", rsp.Error)
	}
	approve := approveURL(rsp.Response.Links)
	if approve == "" {
		return CollectResult{}, fmt.Errorf("paypal: create order missing approve link")
	}
	return CollectResult{
		ProviderRef: rsp.Response.Id,
		Kind:        "redirect",
		URL:         approve,
		Raw: map[string]string{
			"order_id":    rsp.Response.Id,
			"status":      rsp.Response.Status,
			"custom_id":   customID,
			"approve_url": approve,
		},
	}, nil
}

// QueryOrder loads an order and maps its status.
func QueryOrder(ctx context.Context, cfg Config, req QueryRequest) (QueryResult, error) {
	if !cfg.Enabled() {
		return QueryResult{}, fmt.Errorf("paypal: client credentials required")
	}
	if strings.TrimSpace(req.ProviderRef) == "" {
		return QueryResult{}, fmt.Errorf("paypal: order id required")
	}
	client, err := newClient(cfg)
	if err != nil {
		return QueryResult{}, err
	}

	rsp, err := client.OrderDetail(ctx, req.ProviderRef, nil)
	if err != nil {
		return QueryResult{}, err
	}
	if rsp.Code != pp.Success || rsp.Response == nil {
		return QueryResult{}, fmt.Errorf("paypal: order detail failed: %s", rsp.Error)
	}
	return queryFromOrder(rsp.Response), nil
}

// CaptureOrder captures an approved order (return-URL / approved webhook path).
func CaptureOrder(ctx context.Context, cfg Config, orderID string) (QueryResult, error) {
	if !cfg.Enabled() {
		return QueryResult{}, fmt.Errorf("paypal: client credentials required")
	}
	if strings.TrimSpace(orderID) == "" {
		return QueryResult{}, fmt.Errorf("paypal: order id required")
	}
	client, err := newClient(cfg)
	if err != nil {
		return QueryResult{}, err
	}

	rsp, err := client.OrderCapture(ctx, orderID, nil)
	if err != nil {
		return QueryResult{}, err
	}
	if rsp.Code != pp.Success || rsp.Response == nil {
		return QueryResult{}, fmt.Errorf("paypal: capture failed: %s", rsp.Error)
	}
	return queryFromOrder(rsp.Response), nil
}

// RefundCapture refunds a capture by id.
func RefundCapture(ctx context.Context, cfg Config, req RefundRequest) (RefundResult, error) {
	if !cfg.Enabled() {
		return RefundResult{}, fmt.Errorf("paypal: client credentials required")
	}
	if strings.TrimSpace(req.CaptureID) == "" {
		return RefundResult{}, fmt.Errorf("paypal: capture id required")
	}
	client, err := newClientWith(cfg, refundOnce{
		id:   fmt.Sprintf("refund-%d-%s", req.RefundID, req.CaptureID),
		next: RoundTripper,
	})
	if err != nil {
		return RefundResult{}, err
	}

	currency := strings.ToUpper(strings.TrimSpace(req.Currency))
	if currency == "" {
		currency = "USD"
	}
	bm := make(gopay.BodyMap)
	bm.SetBodyMap("amount", func(b gopay.BodyMap) {
		b.Set("value", FormatAmount(req.Amount, AmountScale)).
			Set("currency_code", currency)
	})
	if req.Reason != "" {
		bm.Set("note_to_payer", req.Reason)
	}
	if req.RefundID > 0 {
		bm.Set("custom_id", "R"+strconv.FormatInt(req.RefundID, 10))
	}

	rsp, err := client.PaymentCaptureRefund(ctx, req.CaptureID, bm)
	if err != nil {
		return RefundResult{}, fmt.Errorf("%w: %w", ErrNoAnswer, err)
	}
	if rsp.Code >= 500 || rsp.Code == http.StatusTooManyRequests || rsp.Code == http.StatusConflict {
		return RefundResult{}, fmt.Errorf("%w: http %d", ErrNoAnswer, rsp.Code)
	}
	if rsp.Code != pp.Success || rsp.Response == nil {
		return RefundResult{}, fmt.Errorf("paypal: refund failed: %s", rsp.Error)
	}
	status := "pending"
	switch strings.ToUpper(rsp.Response.Status) {
	case "COMPLETED":
		status = "refunded"
	case "CANCELLED", "FAILED":
		status = "failed"
	}
	return RefundResult{
		ProviderRef: rsp.Response.Id,
		Status:      status,
		Raw: map[string]string{
			"refund_id":  rsp.Response.Id,
			"status":     rsp.Response.Status,
			"capture_id": req.CaptureID,
		},
	}, nil
}

// ParseNotify verifies a PayPal webhook and extracts payment updates.
func ParseNotify(ctx context.Context, cfg Config, r *http.Request) (NotifyResult, error) {
	if !cfg.Enabled() {
		return NotifyResult{}, fmt.Errorf("paypal: client credentials required")
	}
	if strings.TrimSpace(cfg.WebhookID) == "" {
		return NotifyResult{}, fmt.Errorf("paypal: webhook id required")
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return NotifyResult{}, err
	}
	client, err := newClient(cfg)
	if err != nil {
		return NotifyResult{}, err
	}

	var eventPayload any
	if err := json.Unmarshal(body, &eventPayload); err != nil {
		return NotifyResult{}, fmt.Errorf("paypal: webhook json: %w", err)
	}
	bm := make(gopay.BodyMap)
	bm.Set("auth_algo", r.Header.Get("Paypal-Auth-Algo")).
		Set("cert_url", r.Header.Get("Paypal-Cert-Url")).
		Set("transmission_id", r.Header.Get("Paypal-Transmission-Id")).
		Set("transmission_sig", r.Header.Get("Paypal-Transmission-Sig")).
		Set("transmission_time", r.Header.Get("Paypal-Transmission-Time")).
		Set("webhook_id", cfg.WebhookID).
		Set("webhook_event", eventPayload)

	verify, err := client.VerifyWebhookSignature(ctx, bm)
	if err != nil {
		return NotifyResult{}, err
	}
	if verify == nil || !strings.EqualFold(verify.VerificationStatus, "SUCCESS") {
		status := ""
		if verify != nil {
			status = verify.VerificationStatus
		}
		return NotifyResult{}, fmt.Errorf("paypal: webhook verification %s", status)
	}

	var event webhookEvent
	if err := json.Unmarshal(body, &event); err != nil {
		return NotifyResult{}, fmt.Errorf("paypal: webhook json: %w", err)
	}

	result := NotifyResult{ResponseBody: ""}
	switch event.EventType {
	case "CHECKOUT.ORDER.APPROVED":
		orderID := event.resourceID()
		if orderID == "" {
			return result, nil
		}
		captured, err := CaptureOrder(ctx, cfg, orderID)
		if err != nil {
			return NotifyResult{}, err
		}
		if captured.Status == "paid" {
			result.Updates = append(result.Updates, NotifyUpdate{
				PaymentID:   PaymentID(captured.Raw["custom_id"]),
				ProviderRef: orderID,
				Status:      "paid",
				PaidAmount:  captured.PaidAmount,
				CaptureID:   captured.CaptureID,
				Metadata: map[string]string{
					"capture_id": captured.CaptureID,
					"custom_id":  captured.Raw["custom_id"],
				},
			})
		}
	case "PAYMENT.CAPTURE.COMPLETED":
		orderID := event.orderID()
		customID := event.resourceCustomID()
		amount := ParseAmount(event.resourceAmountValue(), AmountScale)
		result.Updates = append(result.Updates, NotifyUpdate{
			PaymentID:   PaymentID(customID),
			ProviderRef: orderID,
			Status:      "paid",
			PaidAmount:  amount,
			CaptureID:   event.resourceID(),
			Metadata: map[string]string{
				"capture_id": event.resourceID(),
				"custom_id":  customID,
			},
		})
	case "PAYMENT.CAPTURE.DENIED", "CHECKOUT.ORDER.VOIDED":
		customID := event.resourceCustomID()
		result.Updates = append(result.Updates, NotifyUpdate{
			PaymentID:   PaymentID(customID),
			ProviderRef: event.orderID(),
			Status:      "failed",
			Metadata:    map[string]string{"custom_id": customID},
		})
	}
	return result, nil
}

// NotifiedPayment reads which payment a webhook is about, before anything is
// verified: only to choose the credential that verifies it.
func NotifiedPayment(body []byte) (paymentID int64, orderID string) {
	var event webhookEvent
	_ = json.Unmarshal(body, &event)
	return PaymentID(event.resourceCustomID()), event.orderID()
}

type webhookEvent struct {
	EventType string          `json:"event_type"`
	Resource  json.RawMessage `json:"resource"`
}

// orderID is the order the event is about, or "" when a capture names none.
func (e webhookEvent) orderID() string {
	if strings.HasPrefix(e.EventType, "CHECKOUT.ORDER.") {
		return e.resourceID()
	}
	return e.supplementaryOrderID()
}

func (e webhookEvent) resourceID() string {
	var m map[string]any
	_ = json.Unmarshal(e.Resource, &m)
	if id, ok := m["id"].(string); ok {
		return id
	}
	return ""
}

func (e webhookEvent) resourceCustomID() string {
	var m map[string]any
	_ = json.Unmarshal(e.Resource, &m)
	if id, ok := m["custom_id"].(string); ok {
		return id
	}
	if pu, ok := m["purchase_units"].([]any); ok && len(pu) > 0 {
		if unit, ok := pu[0].(map[string]any); ok {
			if id, ok := unit["custom_id"].(string); ok {
				return id
			}
			if id, ok := unit["reference_id"].(string); ok {
				return id
			}
		}
	}
	return ""
}

func (e webhookEvent) resourceAmountValue() string {
	var m map[string]any
	_ = json.Unmarshal(e.Resource, &m)
	if amount, ok := m["amount"].(map[string]any); ok {
		if v, ok := amount["value"].(string); ok {
			return v
		}
	}
	return ""
}

func (e webhookEvent) supplementaryOrderID() string {
	var m map[string]any
	_ = json.Unmarshal(e.Resource, &m)
	if links, ok := m["supplementary_data"].(map[string]any); ok {
		if rel, ok := links["related_ids"].(map[string]any); ok {
			if id, ok := rel["order_id"].(string); ok {
				return id
			}
		}
	}
	// Some capture payloads nest order id under supplementary_data differently.
	if sd, ok := m["supplementary_data"].(map[string]any); ok {
		if rel, ok := sd["related_ids"].(map[string]any); ok {
			if id, ok := rel["order_id"].(string); ok {
				return id
			}
		}
	}
	return ""
}

func queryFromOrder(order *pp.OrderDetail) QueryResult {
	out := QueryResult{
		ProviderRef: order.Id,
		Status:      MapOrderStatus(order.Status),
		Raw: map[string]string{
			"order_id": order.Id,
			"status":   order.Status,
		},
	}
	if len(order.PurchaseUnits) > 0 && order.PurchaseUnits[0] != nil {
		unit := order.PurchaseUnits[0]
		out.Raw["custom_id"] = unit.CustomId
		if unit.CustomId == "" {
			out.Raw["custom_id"] = unit.ReferenceId
		}
		if unit.Amount != nil {
			out.Currency = unit.Amount.CurrencyCode
			out.Amount = ParseAmount(unit.Amount.Value, AmountScale)
		}
		if unit.Payments != nil {
			for _, cap := range unit.Payments.Captures {
				if cap == nil {
					continue
				}
				out.CaptureID = cap.Id
				out.Raw["capture_id"] = cap.Id
				if strings.EqualFold(cap.Status, "COMPLETED") {
					out.Status = "paid"
					if cap.Amount != nil {
						out.PaidAmount = ParseAmount(cap.Amount.Value, AmountScale)
						out.Currency = cap.Amount.CurrencyCode
					}
				}
			}
		}
	}
	if out.Status == "paid" && out.PaidAmount == 0 {
		out.PaidAmount = out.Amount
	}
	return out
}

func approveURL(links []*pp.Link) string {
	for _, link := range links {
		if link != nil && strings.EqualFold(link.Rel, "approve") {
			return link.Href
		}
	}
	return ""
}

// ErrNoAnswer means a refund may have reached PayPal but its outcome is
// unknown (a timeout, a server error).
var ErrNoAnswer = errors.New("paypal: no answer")

// refundOnce names a refund in the header that makes PayPal treat a repeat as
// the same refund, which the SDK has no option for.
type refundOnce struct {
	id   string
	next http.RoundTripper
}

func (t refundOnce) RoundTrip(req *http.Request) (*http.Response, error) {
	if strings.HasSuffix(req.URL.Path, "/refund") {
		req = req.Clone(req.Context())
		req.Header.Set("PayPal-Request-Id", t.id)
	}
	if t.next == nil {
		return http.DefaultTransport.RoundTrip(req)
	}
	return t.next.RoundTrip(req)
}

func newClient(cfg Config) (*pp.Client, error) { return newClientWith(cfg, RoundTripper) }

func newClientWith(cfg Config, transport http.RoundTripper) (*pp.Client, error) {
	opts := []pp.Option{pp.WithoutAutoRefreshToken()}
	if cfg.APIBase != "" {
		opts = append(opts, pp.WithProxyUrl(cfg.APIBase, cfg.APIBase))
	}
	if transport != nil {
		xc := xhttp.NewClient()
		xc.SetTransport(transport)
		opts = append(opts, pp.WithHttpClient(xc))
	}
	return pp.NewClient(cfg.ClientID, cfg.Secret, !cfg.Sandbox, opts...)
}

// FormatAmount turns minor units into PayPal's major-unit decimal string.
func FormatAmount(minor, scale int64) string {
	if scale <= 1 {
		return strconv.FormatInt(minor, 10)
	}
	neg := minor < 0
	if neg {
		minor = -minor
	}
	whole := minor / scale
	frac := minor % scale
	digits := 0
	for s := scale; s > 1; s /= 10 {
		digits++
	}
	out := fmt.Sprintf("%d.%0*d", whole, digits, frac)
	if neg {
		return "-" + out
	}
	return out
}

// ParseAmount turns a PayPal major-unit string into minor units.
func ParseAmount(value string, scale int64) int64 {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	neg := strings.HasPrefix(value, "-")
	value = strings.TrimPrefix(value, "-")
	parts := strings.SplitN(value, ".", 2)
	whole, _ := strconv.ParseInt(parts[0], 10, 64)
	var frac int64
	if len(parts) == 2 {
		fracStr := parts[1]
		digits := 0
		for s := scale; s > 1; s /= 10 {
			digits++
		}
		if len(fracStr) > digits {
			fracStr = fracStr[:digits]
		}
		for len(fracStr) < digits {
			fracStr += "0"
		}
		frac, _ = strconv.ParseInt(fracStr, 10, 64)
	}
	out := whole*scale + frac
	if neg {
		return -out
	}
	return out
}

// MapOrderStatus maps PayPal order status onto paid / failed / pending.
func MapOrderStatus(status string) string {
	switch strings.ToUpper(status) {
	case "COMPLETED":
		return "paid"
	case "VOIDED", "DENIED":
		return "failed"
	default:
		return "pending"
	}
}

// merchantCustomID encodes our payment id for PayPal custom_id / reference_id.
func merchantCustomID(id int64, now time.Time) string {
	return "P" + strconv.FormatInt(id, 10) + "T" + strconv.FormatInt(now.Unix(), 10)
}

// PaymentID returns the payment id inside a merchant custom id, or 0.
func PaymentID(sn string) int64 {
	rest, ok := strings.CutPrefix(sn, "P")
	if !ok {
		return 0
	}
	idPart, _, _ := strings.Cut(rest, "T")
	id, _ := strconv.ParseInt(idPart, 10, 64)
	return id
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
