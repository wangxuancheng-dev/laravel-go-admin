package orders

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/google/uuid"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/events"
	"app/internal/module"
	"app/modules/payments"
)

// Snapshot is what was bought, copied onto the order.
type Snapshot struct {
	SKU      string `json:"sku"`
	Name     string `json:"name"`
	Quantity int    `json:"quantity"`
}

type newOrder struct {
	Source   string
	SourceID int64
	// Amount is in whole currency units, as the storefront shows it.
	Amount   int64
	Product  Snapshot
	Metadata map[string]string
}

// place records the order and starts its collect payment: the one write path
// for new orders. A checkout the provider refuses leaves the order failed.
func place(r *web.Request, in newOrder) (Order, module.PaymentCheckoutResult, error) {
	method, err := payments.ResolveCollect(r, in.Source, in.SourceID)
	if err != nil {
		return Order{}, module.PaymentCheckoutResult{}, err
	}
	product, err := json.Marshal(in.Product)
	if err != nil {
		return Order{}, module.PaymentCheckoutResult{}, err
	}
	if in.Metadata == nil {
		in.Metadata = map[string]string{}
	}
	metadata, err := json.Marshal(in.Metadata)
	if err != nil {
		return Order{}, module.PaymentCheckoutResult{}, err
	}
	order := Order{
		Number:   uuid.NewString(),
		Amount:   method.Amount(in.Amount),
		Currency: method.Currency(),
		Status:   StatusPending,
		Product:  string(product),
		Metadata: string(metadata),
	}
	if err := model.Create(r, &order); err != nil {
		return Order{}, module.PaymentCheckoutResult{}, err
	}

	paymentMeta := map[string]string{
		"order_id":     strconv.FormatInt(order.ID, 10),
		"order_number": order.Number,
	}
	paymentMeta = payments.MergeMetadata(paymentMeta, payments.ClientMetadata(in.Metadata))
	payment, result, err := method.Collect(r, payments.CreateInput{
		Source:         SourceOrder,
		SourceID:       strconv.FormatInt(order.ID, 10),
		Amount:         in.Amount,
		IdempotencyKey: "order:" + order.Number,
		Metadata:       paymentMeta,
	})
	if err != nil {
		_ = model.Update(r, &order, db.Values{"status": StatusFailed})
		order.Status = StatusFailed
		return order, module.PaymentCheckoutResult{}, err
	}
	if err := model.Update(r, &order, db.Values{"payment_id": payment.ID}); err != nil {
		return order, module.PaymentCheckoutResult{}, err
	}
	order.PaymentID = &payment.ID
	return order, result, nil
}

// cancel closes an order that is still waiting for its payment.
func cancel(ctx context.Context, order *Order) error {
	if order.Status != StatusPending {
		return fmt.Errorf("orders: only a pending order can be cancelled")
	}
	if err := model.Update(ctx, order, db.Values{"status": StatusCancelled}); err != nil {
		return err
	}
	order.Status = StatusCancelled
	return nil
}

// settle finds the order a payment belongs to; nil when it isn't an order's
// or isn't this order's current payment.
func settle(ctx context.Context, payment payments.Payment) (*Order, error) {
	if payment.Source != SourceOrder {
		return nil, nil
	}
	id, err := strconv.ParseInt(payment.SourceID, 10, 64)
	if err != nil {
		return nil, nil
	}
	order, err := model.Find[Order](ctx, id)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	if order.PaymentID != nil && *order.PaymentID != payment.ID {
		return nil, nil
	}
	return &order, nil
}

// MarkPaid completes the order once its payment is paid. A cancelled order
// that was paid anyway is still marked paid: the money arrived.
func MarkPaid(ctx context.Context, e payments.Paid) error {
	order, err := settle(ctx, e.Payment)
	if err != nil || order == nil || order.Status == StatusPaid {
		return err
	}
	if order.Status == StatusFailed {
		return fmt.Errorf("orders: payment %d arrived for failed order %d", e.Payment.ID, order.ID)
	}
	if order.Amount != e.Payment.Amount || !payments.SameCurrency(order.Currency, e.Payment.Currency) {
		return fmt.Errorf("orders: payment %d (%d %s) does not match order %d (%d %s)",
			e.Payment.ID, e.Payment.Amount, e.Payment.Currency, order.ID, order.Amount, order.Currency)
	}
	paidAt := date.Now(ctx)
	if e.Payment.PaidAt != nil {
		paidAt = *e.Payment.PaidAt
	}
	if err := model.Update(ctx, order, db.Values{
		"status": StatusPaid, "paid_at": paidAt, "payment_id": e.Payment.ID,
	}); err != nil {
		return err
	}
	order.Status = StatusPaid
	order.PaidAt = &paidAt
	events.Publish(ctx, Paid{Order: *order})
	return nil
}

// MarkFailed fails a pending order whose payment failed.
func MarkFailed(ctx context.Context, e payments.Failed) error {
	order, err := settle(ctx, e.Payment)
	if err != nil || order == nil || order.Status != StatusPending {
		return err
	}
	if err := model.Update(ctx, order, db.Values{"status": StatusFailed}); err != nil {
		return err
	}
	order.Status = StatusFailed
	events.Publish(ctx, Failed{Order: *order})
	return nil
}
