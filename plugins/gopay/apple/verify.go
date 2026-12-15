package apple

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	sdk "github.com/go-pay/gopay/apple"
	"github.com/go-pay/gopay/pkg/xhttp"
)

// RoundTripper, when set by the host app, wraps verifyReceipt so private and
// metadata targets are refused at dial time.
var RoundTripper http.RoundTripper

// verifyReceipt calls Apple's verifyReceipt; tests may replace it.
var verifyReceipt = defaultVerifyReceipt

func defaultVerifyReceipt(ctx context.Context, url, pwd, receipt string) (*sdk.VerifyResponse, error) {
	client := xhttp.NewClient()
	if RoundTripper != nil {
		client.SetTransport(RoundTripper)
	}
	req := &sdk.VerifyRequest{Receipt: receipt, Password: pwd}
	rsp := new(sdk.VerifyResponse)
	_, err := client.Req(xhttp.TypeJSON).Post(url).SendStruct(req).EndStruct(ctx, rsp)
	if err != nil {
		return nil, err
	}
	return rsp, nil
}

// SettleRequest is a client-posted receipt for a pending payment.
type SettleRequest struct {
	PaymentID int64
	Receipt   string
	ProductID string
}

// SettleResult is a verified receipt outcome.
type SettleResult struct {
	PaymentID   int64
	ProviderRef string
	Status      string // paid or failed
	ProductID   string
	Raw         map[string]string
}

// NotifyResult mirrors other channel notify payloads for the host.
type NotifyResult struct {
	Updates      []NotifyUpdate
	ResponseBody string
}

// NotifyUpdate is one paid/failed transition.
type NotifyUpdate struct {
	PaymentID   int64
	ProviderRef string
	Status      string
	Metadata    map[string]string
}

// Settle verifies a receipt and returns a paid update when Apple accepts it.
func Settle(ctx context.Context, cfg Config, req SettleRequest) (SettleResult, error) {
	if !cfg.Enabled() {
		return SettleResult{}, fmt.Errorf("apple: shared secret required")
	}
	if strings.TrimSpace(req.Receipt) == "" {
		return SettleResult{}, fmt.Errorf("apple: receipt required")
	}
	if req.PaymentID <= 0 {
		return SettleResult{}, fmt.Errorf("apple: payment id required")
	}

	url := verifyURL(cfg)
	rsp, err := verifyReceipt(ctx, url, cfg.SharedSecret, req.Receipt)
	if err != nil {
		return SettleResult{}, err
	}
	// 21007: sandbox receipt was sent to production — retry sandbox.
	if rsp != nil && rsp.Status == 21007 && !cfg.Sandbox && cfg.VerifyURL == "" {
		rsp, err = verifyReceipt(ctx, sdk.UrlSandbox, cfg.SharedSecret, req.Receipt)
		if err != nil {
			return SettleResult{}, err
		}
	}
	if rsp == nil {
		return SettleResult{}, fmt.Errorf("apple: empty verify response")
	}

	raw := map[string]string{
		"status":      strconv.Itoa(rsp.Status),
		"environment": rsp.Environment,
	}
	if rsp.Status != 0 {
		return SettleResult{
			PaymentID: req.PaymentID,
			Status:    "failed",
			Raw:       raw,
		}, nil
	}

	productID, transactionID := pickPurchase(rsp, req.ProductID, cfg.BundleID)
	if cfg.BundleID != "" && rsp.Receipt != nil && rsp.Receipt.BundleId != "" &&
		rsp.Receipt.BundleId != cfg.BundleID {
		return SettleResult{}, fmt.Errorf("apple: bundle id mismatch")
	}
	if productID != "" {
		raw["product_id"] = productID
	}
	if transactionID != "" {
		raw["transaction_id"] = transactionID
	}
	ref := transactionID
	if ref == "" {
		ref = "apple-" + strconv.FormatInt(req.PaymentID, 10)
	}
	return SettleResult{
		PaymentID:   req.PaymentID,
		ProviderRef: ref,
		Status:      "paid",
		ProductID:   productID,
		Raw:         raw,
	}, nil
}

// ParseSettleNotify reads payment_id + receipt from a form or JSON-ish map.
func ParseSettleNotify(cfg Config, values map[string]string) (SettleRequest, error) {
	id, _ := strconv.ParseInt(strings.TrimSpace(values["payment_id"]), 10, 64)
	return SettleRequest{
		PaymentID: id,
		Receipt:   strings.TrimSpace(values["receipt"]),
		ProductID: strings.TrimSpace(values["product_id"]),
	}, nil
}

func verifyURL(cfg Config) string {
	if cfg.VerifyURL != "" {
		return cfg.VerifyURL
	}
	if cfg.Sandbox {
		return sdk.UrlSandbox
	}
	return sdk.UrlProd
}

func pickPurchase(rsp *sdk.VerifyResponse, wantProduct, bundleID string) (productID, transactionID string) {
	_ = bundleID
	if rsp.Receipt != nil {
		for _, item := range rsp.Receipt.InApp {
			if item == nil {
				continue
			}
			if wantProduct != "" && item.ProductId != wantProduct {
				continue
			}
			return item.ProductId, item.TransactionId
		}
	}
	for _, item := range rsp.LatestReceiptInfo {
		if item == nil {
			continue
		}
		if wantProduct != "" && item.ProductId != wantProduct {
			continue
		}
		return item.ProductId, item.TransactionId
	}
	return wantProduct, ""
}
