package stripe

import (
	"context"
	"fmt"
	"strconv"

	"app/internal/module"
	"app/modules/payments"
	stripeplugin "plugins/stripe"
)

const providerName = "stripe"

var provider = module.PaymentProvider{
	Name:         providerName,
	Capabilities: []string{"portal"},
	AmountScale:  1,
	Enabled:      func() bool { return stripeplugin.FromEnv().Enabled() },
	Checkout:     checkout,
	Notify:       notify,
	Portal:       portal,
	CustomerURL:  func(customerID string) string { return stripeplugin.FromEnv().CustomerURL(customerID) },
}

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
	session, err := stripeplugin.CreateCheckout(ctx, cfg, req.CustomerID, plan, priceID, clientRef,
		strconv.FormatInt(req.ID, 10), req.SuccessURL, req.CancelURL)
	if err != nil {
		return module.PaymentCheckoutResult{}, err
	}
	return module.PaymentCheckoutResult{
		Kind:        payments.CheckoutRedirect,
		URL:         session.URL,
		ProviderRef: session.ID,
	}, nil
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
