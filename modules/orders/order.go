package orders

import "time"

const (
	StatusPending   = "pending"
	StatusPaid      = "paid"
	StatusFailed    = "failed"
	StatusCancelled = "cancelled"

	// SourceOrder is the payments.Payment source of an order's charge; the
	// payment's source_id is the order's id.
	SourceOrder = "order"
)

// Order is a visitor's purchase, paid through one collect payment. Product is
// a JSON snapshot taken when the order was made, so later catalog edits don't
// rewrite what was bought. Amount is in the payment's unit (what the provider
// is asked to charge), matching payments.Amount; AmountScale is how many of
// that unit make one of the currency (100 for cents).
type Order struct {
	ID          int64      `json:"id"`
	Number      string     `json:"number"`
	UserID      *int64     `json:"user_id"`
	MemberID    *int64     `json:"member_id"`
	Amount      int64      `json:"amount"`
	AmountScale int64      `json:"amount_scale" db:",default"`
	Currency    string     `json:"currency"`
	Status      string     `json:"status" db:",default"`
	Product     string     `json:"product" db:",default"`
	Metadata    string     `json:"metadata" db:",default"`
	PaymentID   *int64     `json:"payment_id"`
	PaidAt      *time.Time `json:"paid_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

func (Order) TableName() string { return "orders" }
