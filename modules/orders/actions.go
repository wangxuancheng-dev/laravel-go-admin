package orders

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/events"
	"app/internal/module"
	"app/modules/payments"
)

// Snapshot is what was bought, copied onto the order. There is no quantity:
// the visitor picks the amount, so a count they claimed couldn't be checked
// against what they paid.
type Snapshot struct {
	SKU  string `json:"sku"`
	Name string `json:"name"`
}

// PlaceInput is a new visitor (or member) order.
type PlaceInput struct {
	Source   string
	SourceID int64
	// Amount is in whole currency units, as shown at checkout.
	Amount   int64
	Metadata map[string]string
	MemberID *int64
}

// Place records the order and starts its collect payment: the one write path
// for new orders. A checkout the provider refuses leaves the order failed.
func Place(r *web.Request, in PlaceInput) (Order, module.PaymentCheckoutResult, error) {
	return place(r, in)
}

func place(r *web.Request, in PlaceInput) (Order, module.PaymentCheckoutResult, error) {
	method, err := payments.ResolveCollect(r, in.Source, in.SourceID)
	if err != nil {
		return Order{}, module.PaymentCheckoutResult{}, err
	}
	if err := payments.AssertMajorInRange(r, method.Product, in.Amount); err != nil {
		return Order{}, module.PaymentCheckoutResult{}, err
	}
	// Snapshot comes from the collect method, not the client: a visitor picks
	// the amount, not what they bought.
	product, err := json.Marshal(Snapshot{
		SKU:  strconv.FormatInt(method.Product.ID, 10),
		Name: method.Product.Name,
	})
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
		Number:      uuid.NewString(),
		MemberID:    in.MemberID,
		Amount:      method.Amount(in.Amount),
		AmountScale: method.Product.AmountScale,
		Currency:    method.Currency(),
		Status:      StatusPending,
		Product:     string(product),
		Metadata:    string(metadata),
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

// MemberOrder is a short purchase row for the member account page.
type MemberOrder struct {
	ID          int64   `json:"id"`
	Number      string  `json:"number"`
	Status      string  `json:"status"`
	Amount      int64   `json:"amount"`
	AmountScale int64   `json:"amount_scale"`
	Currency    string  `json:"currency"`
	Product     string  `json:"product"`
	PaidAt      *string `json:"paid_at"`
	CreatedAt   string  `json:"created_at"`
	// Provider is the payment channel the order was paid through, filled
	// for one order only.
	Provider string `json:"provider,omitempty"`
}

// ForMember lists a member's recent orders, newest first.
func ForMember(ctx context.Context, memberID int64, limit int) ([]MemberOrder, error) {
	return MemberOrdersBefore(ctx, memberID, 0, limit)
}

// MemberOrdersBefore lists a member's orders older than the order with id
// before (all of them for 0), newest first.
func MemberOrdersBefore(ctx context.Context, memberID, before int64, limit int) ([]MemberOrder, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := model.Query[Order]().
		Where("member_id", "=", memberID).
		When(before > 0, func(q *model.Builder[Order]) *model.Builder[Order] { return q.Where("id", "<", before) }).
		OrderByDesc("id").
		Limit(limit).
		Get(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]MemberOrder, 0, len(rows))
	for _, row := range rows {
		out = append(out, memberOrder(row))
	}
	return out, nil
}

// MemberOrderNamed is the member's order with number, with the channel it
// was paid through; a not-found error for anyone else's.
func MemberOrderNamed(ctx context.Context, memberID int64, number string) (MemberOrder, error) {
	row, err := model.Query[Order]().Where("member_id", "=", memberID).Where("number", "=", number).First(ctx)
	if err != nil {
		return MemberOrder{}, err
	}
	item := memberOrder(row)
	if row.PaymentID != nil {
		paid, err := model.Query[payments.Payment]().Find(ctx, *row.PaymentID)
		if err != nil && !db.IsNotFound(err) {
			return MemberOrder{}, err
		}
		item.Provider = paid.Provider
	}
	return item, nil
}

func memberOrder(row Order) MemberOrder {
	item := MemberOrder{
		ID: row.ID, Number: row.Number, Status: row.Status, Amount: row.Amount,
		AmountScale: row.AmountScale, Currency: row.Currency, Product: row.Product,
		CreatedAt: row.CreatedAt.UTC().Format(time.RFC3339),
	}
	if row.PaidAt != nil {
		s := row.PaidAt.UTC().Format(time.RFC3339)
		item.PaidAt = &s
	}
	return item
}

// cancel closes an order that is still waiting for its payment.
func cancel(ctx context.Context, order *Order) error {
	if order.Status != StatusPending {
		return fmt.Errorf("orders: only a pending order can be cancelled")
	}
	n, err := db.Table("orders").
		WhereEq("id", order.ID).
		WhereEq("status", StatusPending).
		Update(ctx, db.Values{"status": StatusCancelled})
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("orders: order already settled")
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
	if err != nil || order == nil {
		return err
	}
	if order.Status == StatusPaid {
		return nil
	}
	if order.Status == StatusFailed {
		return fmt.Errorf("orders: payment %d arrived for failed order %d", e.Payment.ID, order.ID)
	}
	if order.Amount != e.Payment.Amount || !payments.SameCurrency(order.Currency, e.Payment.Currency) {
		// Leave the order pending: the payment already settled, so failing the
		// hook would only retry the channel notify without a safe repair path.
		return nil
	}
	paidAt := date.Now(ctx)
	if e.Payment.PaidAt != nil {
		paidAt = *e.Payment.PaidAt
	}
	n, err := db.Table("orders").
		WhereEq("id", order.ID).
		WhereIn("status", []string{StatusPending, StatusCancelled}).
		Update(ctx, db.Values{
			"status": StatusPaid, "paid_at": paidAt, "payment_id": e.Payment.ID,
		})
	if err != nil {
		return err
	}
	if n == 0 {
		current, findErr := model.Find[Order](ctx, order.ID)
		if findErr != nil {
			return findErr
		}
		if current.Status == StatusPaid {
			return nil
		}
		return fmt.Errorf("orders: order %d settled as %s, cannot mark paid", order.ID, current.Status)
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
	n, err := db.Table("orders").
		WhereEq("id", order.ID).
		WhereEq("status", StatusPending).
		Update(ctx, db.Values{"status": StatusFailed})
	if err != nil {
		return err
	}
	if n == 0 {
		return nil
	}
	order.Status = StatusFailed
	events.Publish(ctx, Failed{Order: *order})
	return nil
}
