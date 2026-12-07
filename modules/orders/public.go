package orders

import (
	"context"
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/modules/payments"
)

type publicOrderForm struct {
	Source   string `json:"source"`
	SourceID int64  `json:"source_id"`
	// Amount is in whole currency units of the payment method.
	Amount   int64             `json:"amount"`
	Product  Snapshot          `json:"product"`
	Metadata map[string]string `json:"metadata"`
}

func (f *publicOrderForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Source, rule.Required, rule.In(payments.OfferingSourceLocal, payments.OfferingSourcePlatform)),
		rule.Field(&f.SourceID, rule.Required, rule.Func(f.methodOK)),
		rule.Field(&f.Amount, rule.Required, rule.Min(1)),
		rule.Field(&f.Product.Name, rule.Required, rule.Max(200)),
		rule.Field(&f.Product.SKU, rule.Max(100)),
		rule.Field(&f.Product.Quantity, rule.Min(0), rule.Max(100_000)),
		rule.Field(&f.Metadata, rule.Max(20)),
	)
}

func (f *publicOrderForm) methodOK(ctx context.Context, field validation.Field) error {
	if f.Source == "" {
		return nil
	}
	if _, err := payments.ResolveCollect(ctx, f.Source, f.SourceID); err != nil {
		return field.Fail("This payment method isn't available.")
	}
	return nil
}

type publicOrder struct {
	Number   string `json:"number"`
	Status   string `json:"status"`
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
}

func publicView(o Order) publicOrder {
	return publicOrder{Number: o.Number, Status: o.Status, Amount: o.Amount, Currency: o.Currency}
}

// PublicStore creates an order and starts its payment.
func PublicStore(r *web.Request) *web.Response {
	form, err := r.Validate[publicOrderForm]()
	if err != nil {
		return web.Fail(err)
	}
	if form.Product.Quantity == 0 {
		form.Product.Quantity = 1
	}
	meta := payments.ClientMetadata(form.Metadata)
	order, result, err := place(r, newOrder{
		Source: form.Source, SourceID: form.SourceID, Amount: form.Amount,
		Product: form.Product, Metadata: meta,
	})
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{
		"order": publicView(order),
		"payment": map[string]any{
			"kind": result.Kind, "url": result.URL, "qrcode": result.QRCode, "params": result.Params,
			"metadata": meta,
		},
	})
}

// PublicShow reports an order's status by its number, for a page polling
// after the visitor returns from the provider.
func PublicShow(r *web.Request) *web.Response {
	order, err := model.Query[Order]().Where("number", "=", r.PathValue("number")).First(r)
	if err != nil {
		if db.IsNotFound(err) {
			return web.Abort(http.StatusNotFound)
		}
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"order": publicView(order)})
}
