package apple

import (
	"context"
	"fmt"
	"net/http"
	"slices"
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
	PaymentID int64
	Status    string // paid or failed
	ProductID string
	// Transactions are the receipt's purchases of the product, refunded ones
	// left out. A receipt may hold several, so the host must take one that no
	// other payment has used.
	Transactions []string
	Raw          map[string]string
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

	if cfg.BundleID != "" && (rsp.Receipt == nil || rsp.Receipt.BundleId != cfg.BundleID) {
		return SettleResult{}, fmt.Errorf("apple: bundle id mismatch")
	}
	productID, transactions := purchases(rsp, req.ProductID)
	if len(transactions) == 0 {
		return SettleResult{}, fmt.Errorf("apple: the receipt holds no purchase of %q", req.ProductID)
	}
	raw["apple_product_id"] = productID
	return SettleResult{
		PaymentID:    req.PaymentID,
		Status:       "paid",
		ProductID:    productID,
		Transactions: transactions,
		Raw:          raw,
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

// purchases lists the transactions of wantProduct, or of the first product in
// the receipt when it is empty.
func purchases(rsp *sdk.VerifyResponse, wantProduct string) (productID string, transactions []string) {
	productID = wantProduct
	add := func(product, transaction, cancelled string) {
		if productID == "" {
			productID = product
		}
		if product != productID || transaction == "" || cancelled != "" || slices.Contains(transactions, transaction) {
			return
		}
		transactions = append(transactions, transaction)
	}
	if rsp.Receipt != nil {
		for _, item := range rsp.Receipt.InApp {
			if item != nil {
				add(item.ProductId, item.TransactionId, item.CancellationDate)
			}
		}
	}
	for _, item := range rsp.LatestReceiptInfo {
		if item != nil {
			add(item.ProductId, item.TransactionId, item.CancellationDate)
		}
	}
	return productID, transactions
}
