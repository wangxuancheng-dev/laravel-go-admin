package stripe

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"app/internal/module"
	"app/internal/tenancy"
	"app/modules/payments"
	stripeplugin "plugins/stripe"
)

const providerName = "stripe"

var provider = module.PaymentProvider{
	Name:         providerName,
	Capabilities: []string{"portal", "invoices", "prices"},
	AmountScale:  1,
	// Checkout sends price IDs; tax, discounts and trials decide the total.
	CatalogPriced: true,
	CredentialFields: []module.PaymentCredentialField{
		{Key: "secret_key", Label: "Secret key", Secret: true, Required: true},
		{Key: "webhook_secret", Label: "Webhook secret", Secret: true, Required: true},
		{Key: "api_base", Label: "API base"},
		{Key: "automatic_tax", Label: "Automatic tax (true/false)"},
	},
	// Credentials live on platform payment_credentials; missing keys fail at checkout.
	Enabled:       func() bool { return true },
	Configured:    stripeConfigured,
	MapCredential: mapCredential,
	Checkout:      checkout,
	Notify:        notify,
	Portal:        portal,
	Invoices:      invoices,
	Prices:        prices,
	Price:         price,
	CustomerURL:   customerURL,
	PricesURL:     pricesURL,
}

func mapCredential(cfg map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range cfg {
		out[k] = v
	}
	return out
}

func stripeConfigured(ctx context.Context) bool {
	params, err := platformParams(ctx)
	if err != nil || len(params) == 0 {
		return false
	}
	return strings.TrimSpace(params["secret_key"]) != "" &&
		strings.TrimSpace(params["webhook_secret"]) != ""
}

func platformParams(ctx context.Context) (map[string]string, error) {
	loadCtx := ctx
	if tenancy.Enabled(ctx) {
		loadCtx = tenancy.Platform(ctx)
	}
	return payments.ActiveProviderParams(loadCtx, providerName)
}

func resolveConfig(ctx context.Context, extra map[string]string) (stripeplugin.Config, error) {
	params, err := platformParams(ctx)
	if err != nil {
		return stripeplugin.Config{}, err
	}
	cfg := stripeplugin.ApplyParams(stripeplugin.DefaultConfig(), params)
	cfg = stripeplugin.ApplyParams(cfg, extra)
	return cfg, nil
}

func requireSecret(cfg stripeplugin.Config) error {
	if !cfg.Enabled() {
		return fmt.Errorf("stripe: secret key required (configure Payments → Credentials)")
	}
	return nil
}

// checkout reads the add-ons from Params: addon_slugs and addon_prices are
// comma-separated lists of the same length, in the same order.
func checkout(ctx context.Context, req module.PaymentCheckout) (module.PaymentCheckoutResult, error) {
	cfg, err := resolveConfig(ctx, req.Params)
	if err != nil {
		return module.PaymentCheckoutResult{}, err
	}
	if err := requireSecret(cfg); err != nil {
		return module.PaymentCheckoutResult{}, err
	}
	plan := req.Params["plan"]
	priceID := req.Params["price_id"]
	if plan == "" || priceID == "" {
		return module.PaymentCheckoutResult{}, fmt.Errorf("stripe: plan and price_id required")
	}
	clientRef := req.Params["client_ref"]
	if clientRef == "" {
		clientRef = req.SourceID
	}
	slugs := splitList(req.Params["addon_slugs"])
	priceIDs := splitList(req.Params["addon_prices"])
	if len(slugs) != len(priceIDs) {
		return module.PaymentCheckoutResult{}, fmt.Errorf("stripe: addon_slugs and addon_prices must match")
	}
	var addons []stripeplugin.Addon
	for i, slug := range slugs {
		addons = append(addons, stripeplugin.Addon{Slug: slug, PriceID: priceIDs[i]})
	}
	session, err := stripeplugin.CreateCheckout(ctx, cfg, stripeplugin.Checkout{
		CustomerID: req.CustomerID,
		Plan:       plan,
		PriceID:    priceID,
		Addons:     addons,
		ClientRef:  clientRef,
		PaymentID:  strconv.FormatInt(req.ID, 10),
		SuccessURL: req.SuccessURL,
		CancelURL:  req.CancelURL,
	})
	if err != nil {
		return module.PaymentCheckoutResult{}, err
	}
	return module.PaymentCheckoutResult{
		Kind:        payments.CheckoutRedirect,
		URL:         session.URL,
		ProviderRef: session.ID,
	}, nil
}

func splitList(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

func portal(ctx context.Context, customerID, returnURL string) (module.PaymentCheckoutResult, error) {
	cfg, err := resolveConfig(ctx, nil)
	if err != nil {
		return module.PaymentCheckoutResult{}, err
	}
	if err := requireSecret(cfg); err != nil {
		return module.PaymentCheckoutResult{}, err
	}
	session, err := stripeplugin.CreatePortal(ctx, cfg, customerID, returnURL)
	if err != nil {
		return module.PaymentCheckoutResult{}, err
	}
	return module.PaymentCheckoutResult{
		Kind:        payments.CheckoutRedirect,
		URL:         session.URL,
		ProviderRef: session.ID,
	}, nil
}

func invoices(ctx context.Context, customerID string) ([]module.PaymentInvoice, error) {
	cfg, err := resolveConfig(ctx, nil)
	if err != nil {
		return nil, err
	}
	if err := requireSecret(cfg); err != nil {
		return nil, err
	}
	list, err := stripeplugin.ListInvoices(ctx, cfg, customerID)
	if err != nil {
		return nil, err
	}
	out := make([]module.PaymentInvoice, 0, len(list))
	for _, inv := range list {
		out = append(out, module.PaymentInvoice{
			ID: inv.ID, Number: inv.Number, Status: inv.Status, Currency: inv.Currency,
			Amount: inv.Total, CreatedAt: time.Unix(inv.Created, 0).UTC(), HostedURL: inv.HostedInvoiceURL, PDFURL: inv.InvoicePDF,
		})
	}
	return out, nil
}

func prices(ctx context.Context) ([]module.PaymentPrice, error) {
	cfg, err := resolveConfig(ctx, nil)
	if err != nil {
		return nil, err
	}
	if err := requireSecret(cfg); err != nil {
		return nil, err
	}
	list, err := stripeplugin.ListPrices(ctx, cfg)
	if err != nil {
		return nil, err
	}
	out := make([]module.PaymentPrice, 0, len(list))
	for _, p := range list {
		out = append(out, toPaymentPrice(p))
	}
	return out, nil
}

func price(ctx context.Context, id string) (module.PaymentPrice, error) {
	cfg, err := resolveConfig(ctx, nil)
	if err != nil {
		return module.PaymentPrice{}, err
	}
	if err := requireSecret(cfg); err != nil {
		return module.PaymentPrice{}, err
	}
	p, err := stripeplugin.GetPrice(ctx, cfg, id)
	if err != nil {
		return module.PaymentPrice{}, err
	}
	return toPaymentPrice(p), nil
}

func toPaymentPrice(p stripeplugin.Price) module.PaymentPrice {
	return module.PaymentPrice{
		ID: p.ID, Currency: p.Currency, UnitAmount: p.UnitAmount,
		Nickname: p.Nickname, ProductName: p.ProductName, Interval: p.Interval,
	}
}

func customerURL(customerID string) string {
	// Without request context we cannot load the secret; use the live dashboard.
	return stripeplugin.Config{SecretKey: "sk_live"}.CustomerURL(customerID)
}

func pricesURL() string {
	return stripeplugin.Config{SecretKey: "sk_live"}.PricesURL()
}
