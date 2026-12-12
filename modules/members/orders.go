package members

import (
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/i18n"
	"app/modules/orders"
	"app/modules/payments"
)

type memberOrderForm struct {
	Source   string            `json:"source"`
	SourceID int64             `json:"source_id"`
	Amount   int64             `json:"amount"`
	Product  orders.Snapshot   `json:"product"`
	Metadata map[string]string `json:"metadata"`
}

func (f *memberOrderForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Source, rule.Required, rule.In(payments.CollectSourceLocal, payments.CollectSourcePlatform)),
		rule.Field(&f.SourceID, rule.Required),
		rule.Field(&f.Amount, rule.Required, rule.Min(1)),
		rule.Field(&f.Product.Quantity, rule.Min(0), rule.Max(100_000)),
		rule.Field(&f.Metadata, rule.Max(20)),
	)
}

// OrderStore places an order for the signed-in member (web session).
func OrderStore(r *web.Request) *web.Response {
	m := Current(r)
	form, err := r.Validate[memberOrderForm]()
	if err != nil {
		return i18n.Fail(r, err)
	}
	id := m.ID
	order, result, err := orders.Place(r, orders.PlaceInput{
		Source: form.Source, SourceID: form.SourceID, Amount: form.Amount,
		Product:  orders.Snapshot{Quantity: form.Product.Quantity},
		Metadata: payments.ClientMetadata(form.Metadata), MemberID: &id,
	})
	if err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "members.order_placed")
	return web.JSON(map[string]any{
		"order": map[string]any{
			"number": order.Number, "status": order.Status,
			"amount": order.Amount, "currency": order.Currency,
		},
		"payment": map[string]any{
			"kind": result.Kind, "url": result.URL, "qrcode": result.QRCode, "params": result.Params,
		},
	})
}
