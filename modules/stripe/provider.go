package stripe

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"app/internal/module"
	"app/modules/payments"
	stripeplugin "plugins/stripe"
)

const providerName = "stripe"

var provider = module.PaymentProvider{
	Name:             providerName,
	Capabilities:     []string{"portal", "invoices", "prices"},
	AmountScale:      1,
	CredentialFields: nil, // STRIPE_* env only; no per-tenant merchant config in DB
	Enabled:          func() bool { return stripeplugin.FromEnv().Enabled() },
	Checkout:         checkout,
	Notify:           notify,
	Portal:           portal,
	Invoices:         invoices,
	Prices:           prices,
	Price:            price,
	CustomerURL:      func(customerID string) string { return stripeplugin.FromEnv().CustomerURL(customerID) },
	PricesURL:        func() string { return stripeplugin.FromEnv().PricesURL() },
}

// checkout reads the add-ons from Params: addon_slugs and addon_prices are
// comma-separated lists of the same length, in the same order.
func checkout(ctx context.Context, req module.PaymentCheckout) (module.PaymentCheckoutResult, error) {
	cfg := stripeplugin.FromEnv()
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
	prices := splitList(req.Params["addon_prices"])
	if len(slugs) != len(prices) {
		return module.PaymentCheckoutResult{}, fmt.Errorf("stripe: addon_slugs and addon_prices must match")
	}
	var addons []stripeplugin.Addon
	for i, slug := range slugs {
		addons = append(addons, stripeplugin.Addon{Slug: slug, PriceID: prices[i]})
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
	cfg := stripeplugin.FromEnv()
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
	list, err := stripeplugin.ListInvoices(ctx, stripeplugin.FromEnv(), customerID)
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
	list, err := stripeplugin.ListPrices(ctx, stripeplugin.FromEnv())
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
	p, err := stripeplugin.GetPrice(ctx, stripeplugin.FromEnv(), id)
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
