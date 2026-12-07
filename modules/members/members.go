package members

import "time"

const (
	StatusActive   = "active"
	StatusDisabled = "disabled"
)

// Member is a C-end customer record managed in the tenant admin. Sign-in for
// visitors is out of scope for this minimal module.
type Member struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Phone     string    `json:"phone" db:",default"`
	Email     string    `json:"email" db:",default"`
	Note      string    `json:"note" db:",default"`
	Status    string    `json:"status" db:",default"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Member) TableName() string { return "members" }
