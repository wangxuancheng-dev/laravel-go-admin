package orders

// Paid and Failed are published once an order's payment settles. Paid is also
// the outgoing webhook "order.paid".
type Paid struct{ Order Order }

type Failed struct{ Order Order }

func (Paid) WebhookEvent() string   { return "order.paid" }
func (Failed) WebhookEvent() string { return "order.failed" }

func (e Paid) WebhookPayload() map[string]any   { return webhookPayload(e.Order) }
func (e Failed) WebhookPayload() map[string]any { return webhookPayload(e.Order) }

func webhookPayload(o Order) map[string]any {
	return map[string]any{
		"id": o.ID, "number": o.Number, "status": o.Status,
		"amount": o.Amount, "amount_scale": o.AmountScale, "currency": o.Currency,
	}
}
