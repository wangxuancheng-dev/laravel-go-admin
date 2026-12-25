package gopay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"app/internal/module"
	"app/internal/tenancy"
	"app/modules/payments"
	"plugins/gopay/apple"
)

const appleName = "apple"

var appleProvider = module.PaymentProvider{
	Name:         appleName,
	Capabilities: []string{payments.DirectionCollect},
	AmountScale:  apple.AmountScale,
	CredentialFields: []module.PaymentCredentialField{
		{Key: "api_secret", Label: "Shared secret", Secret: true, Required: true},
		{Key: "app_id", Label: "Bundle ID", Required: true},
		{Key: "sandbox", Label: "Sandbox (true/false)"},
		{Key: "gateway", Label: "Verify URL override"},
	},
	// The App Store charges its product's price; receipts carry no amount.
	CatalogPriced: true,
	Enabled:       func() bool { return true },
	MapCredential: apple.MapCredential,
	Checkout:      appleCheckout,
	Notify:        appleNotify,
}

func appleCheckout(ctx context.Context, req module.PaymentCheckout) (module.PaymentCheckoutResult, error) {
	cfg := apple.ApplyParams(apple.DefaultConfig(), req.Params)
	if !cfg.Enabled() {
		return module.PaymentCheckoutResult{}, fmt.Errorf("apple: configure Payments → Credentials")
	}
	if req.Params["product_id"] == "" {
		return module.PaymentCheckoutResult{}, errNoProduct
	}
	// Client pays via StoreKit, then POSTs receipt to /payments/apple/notify.
	// The reference is the App Store transaction, known only then.
	return module.PaymentCheckoutResult{
		Kind: payments.CheckoutParams,
		Params: map[string]string{
			"payment_id": strconv.FormatInt(req.ID, 10),
			"bundle_id":  cfg.BundleID,
			"product_id": req.Params["product_id"],
		},
	}, nil
}

// errNoProduct: receipts carry no amount, so the App Store product is all that
// ties a purchase to what the payment is for.
var errNoProduct = errors.New("apple: set product_id (the App Store product) in the payment product's params")

// appleNotify settles a payment with the receipt its buyer posts. Nothing
// about the caller is trusted: a refused receipt changes nothing, and the
// product comes from the payment, not the form.
func appleNotify(r *web.Request) (module.PaymentNotifyResult, error) {
	values, err := appleNotifyValues(r)
	if err != nil {
		return module.PaymentNotifyResult{}, err
	}
	req, err := apple.ParseSettleNotify(apple.Config{}, values)
	if err != nil {
		return module.PaymentNotifyResult{}, err
	}
	params, err := payments.CredentialParamsForPaymentID(r, req.PaymentID, appleName)
	if err != nil {
		return module.PaymentNotifyResult{}, err
	}
	if req.ProductID = params["product_id"]; req.ProductID == "" {
		return module.PaymentNotifyResult{}, errNoProduct
	}
	settled, err := apple.Settle(r.Context(), apple.ApplyParams(apple.DefaultConfig(), params), req)
	if err != nil {
		return module.PaymentNotifyResult{}, err
	}
	if settled.Status != payments.StatusPaid {
		return module.PaymentNotifyResult{}, fmt.Errorf("apple: receipt refused with status %s", settled.Raw["status"])
	}
	transaction, err := claimTransaction(r, settled)
	if err != nil {
		return module.PaymentNotifyResult{}, err
	}
	return module.PaymentNotifyResult{
		Updates: []module.PaymentUpdate{{
			PaymentID:   settled.PaymentID,
			Provider:    appleName,
			ProviderRef: transaction,
			Status:      settled.Status,
			Metadata:    settled.Raw,
		}},
		Response: web.Text("OK"),
	}, nil
}

// claimTransaction picks the receipt's purchase that pays for this payment:
// one it already has, else one nobody used. Claims are kept in the platform
// database, since workspaces may sell through the same app.
func claimTransaction(ctx context.Context, settled apple.SettleResult) (string, error) {
	platform := tenancy.Platform(ctx)
	owner := strconv.FormatInt(settled.PaymentID, 10)
	if tenant := tenancy.From(ctx).Tenant; tenant != nil {
		owner = tenant.Code + ":" + owner
	}
	// A retry finds its own claim first, however the receipt grew since.
	mine, err := db.Table("apple_transactions").WhereEq("owner", owner).
		WhereIn("transaction_id", settled.Transactions).Limit(1).Pluck[string](platform, "transaction_id")
	if err != nil {
		return "", err
	}
	if len(mine) > 0 {
		return mine[0], nil
	}
	for _, transaction := range settled.Transactions {
		n, err := db.Table("apple_transactions").InsertOrIgnore(platform, db.Values{
			"transaction_id": transaction, "owner": owner, "created_at": date.Now(ctx),
		})
		if err != nil {
			return "", err
		}
		if n == 1 {
			return transaction, nil
		}
	}
	return "", errors.New("apple: the receipt's purchases already paid for other payments")
}

func createAppleTransactionsTable(ctx context.Context) error {
	return schema.Create(ctx, "apple_transactions", func(table *schema.Blueprint) {
		table.ID()
		table.String("transaction_id").Length(100).Unique()
		table.String("owner").Length(100).Unique() // tenant code and payment id
		table.Timestamp("created_at")
	})
}

func appleNotifyValues(r *web.Request) (map[string]string, error) {
	out := map[string]string{}
	if err := r.ParseForm(); err == nil {
		for k, vs := range r.Form {
			if len(vs) > 0 {
				out[k] = vs[0]
			}
		}
	}
	if out["receipt"] != "" && out["payment_id"] != "" {
		return out, nil
	}
	body, err := io.ReadAll(r.Request.Body)
	if err != nil {
		return nil, err
	}
	if len(body) > 0 {
		var payload map[string]any
		if err := json.Unmarshal(body, &payload); err == nil {
			for _, key := range []string{"payment_id", "receipt"} {
				if v, ok := payload[key]; ok {
					out[key] = fmt.Sprint(v)
				}
			}
		}
	}
	if out["receipt"] == "" {
		return nil, fmt.Errorf("apple: receipt required")
	}
	return out, nil
}
