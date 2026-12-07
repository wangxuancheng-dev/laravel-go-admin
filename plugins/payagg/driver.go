package payagg

import (
	"context"
	"errors"
	"net/http"
)

// ErrUnsupported means this driver does not implement the called operation.
var ErrUnsupported = errors.New("payagg: unsupported")

// Config is merchant credentials the host fills from env or its own DB.
type Config struct {
	MerchantSn string
	APISecret  string
	Gateway    string
}

func (c Config) Enabled() bool {
	return c.MerchantSn != "" && c.APISecret != "" && c.Gateway != ""
}

// CollectRequest starts a collect / pay-in.
type CollectRequest struct {
	ID       int64
	Amount   int64
	Currency string
	Params   map[string]string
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

// Driver is one payment channel. Hosts adapt this to their own HTTP/DB layer.
// Methods the channel does not support should return ErrUnsupported.
type Driver interface {
	Name() string
	AmountScale() int64
	Capabilities() []string
	// MapCredential turns a host credential map into Collect/Payout Params keys.
	MapCredential(cfg map[string]string) map[string]string
	// ApplyParams overlays driver-prefixed params onto cfg (e.g. ocean_api_secret).
	ApplyParams(cfg Config, params map[string]string) Config

	Collect(ctx context.Context, cfg Config, req CollectRequest) (CollectResult, error)
	ParseCollectNotify(r *http.Request, cfg Config) (NotifyResult, error)
	QueryCollect(ctx context.Context, cfg Config, req QueryRequest) (QueryResult, error)

	Payout(ctx context.Context, cfg Config, req PayoutRequest) (PayoutResult, error)
	ParsePayoutNotify(r *http.Request, cfg Config) (NotifyResult, error)
	QueryPayout(ctx context.Context, cfg Config, req QueryRequest) (QueryResult, error)

	Balance(ctx context.Context, cfg Config) ([]Balance, error)
	ParsePayoutConfirm(r *http.Request, cfg Config) (ConfirmParse, error)
}
