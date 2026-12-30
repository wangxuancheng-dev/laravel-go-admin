package members

import (
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/i18n"
	"app/modules/orders"
	"app/modules/payments"
)

type OrderForm struct {
	Source   string            `json:"source"`
	SourceID int64             `json:"source_id"`
	Amount   int64             `json:"amount"`
	Metadata map[string]string `json:"metadata"`
}

func (f *OrderForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Source, rule.Required, rule.In(payments.CollectSourceLocal, payments.CollectSourcePlatform)),
		rule.Field(&f.SourceID, rule.Required),
		rule.Field(&f.Amount, rule.Required, rule.Min(1)),
		rule.Field(&f.Metadata, rule.Max(20)),
	)
}

// OrderStore places an order for the signed-in member (web session).
func OrderStore(r *web.Request) *web.Response {
	placed, res := placeOrder(r)
	if res != nil {
		return res
	}
	i18n.Flash(r, "status", "Order placed.")
	return web.JSON(placed)
}

// placeOrder places an order for the signed-in member and answers with it
// and how to pay, for the web page and the app API alike.
func placeOrder(r *web.Request) (map[string]any, *web.Response) {
	m := Current(r)
	form, err := r.Validate[OrderForm]()
	if err != nil {
		return nil, web.Fail(err)
	}
	id := m.ID
	order, result, err := orders.Place(r, orders.PlaceInput{
		Source: form.Source, SourceID: form.SourceID, Amount: form.Amount,
		Metadata: payments.ClientMetadata(form.Metadata), MemberID: &id,
	})
	if err != nil {
		return nil, web.Fail(err)
	}
	return map[string]any{
		"order": map[string]any{
			"number": order.Number, "status": order.Status,
			"amount": order.Amount, "amount_scale": order.AmountScale, "currency": order.Currency,
		},
		"payment": map[string]any{
			"kind": result.Kind, "url": result.URL, "qrcode": result.QRCode, "params": result.Params,
		},
	}, nil
}
