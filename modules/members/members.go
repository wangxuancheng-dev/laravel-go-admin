package members

import "time"

const (
	StatusActive   = "active"
	StatusDisabled = "disabled"
)

// Member is a customer record managed in the tenant admin. Visitors sign in
// through the module's own session (not auth.Session / users).
type Member struct {
	ID              int64      `json:"id"`
	Name            string     `json:"name"`
	Phone           string     `json:"phone" db:",default"`
	Email           string     `json:"email" db:",default"`
	Password        string     `json:"-"`
	Note            string     `json:"note" db:",default"`
	Status          string     `json:"status" db:",default"`
	EmailVerifiedAt *time.Time `json:"email_verified_at"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	// CanSignIn is filled for admin list props; not a column.
	CanSignIn bool `json:"can_sign_in" db:"-"`
}

func (Member) TableName() string { return "members" }

func (m Member) maySignIn() bool {
	return m.Status == StatusActive && m.Password != "" && m.Email != ""
}

func (m Member) emailVerified() bool {
	return m.EmailVerifiedAt != nil
}
