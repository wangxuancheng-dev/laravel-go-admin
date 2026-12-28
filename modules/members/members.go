package members

import (
	"context"
	"time"

	"go.laravel.com/model"

	"app/authz"
	"app/internal/features"
	"app/modules/privacy"
)

func init() {
	privacy.Register(privacy.Source{
		Type: "member",
		Allow: func(ctx context.Context) bool {
			return authz.Can(ctx, "members.view") && features.Enabled(ctx, Feature)
		},
		Fields: func(ctx context.Context, id int64) (map[string]string, error) {
			m, err := model.Find[Member](ctx, id)
			return map[string]string{"phone": m.Phone, "email": m.Email}, err
		},
	})
}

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
	// PhoneVerifiedAt is when a texted code proved Phone is theirs; only a
	// verified number signs in.
	PhoneVerifiedAt *time.Time `json:"phone_verified_at"`
	// Provider and ProviderID are the outside account (Google, an OIDC app…)
	// the member signs in with, if any.
	Provider   *string   `json:"provider"`
	ProviderID *string   `json:"-"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
	// CanSignIn is filled by Masked; not a column.
	CanSignIn bool `json:"can_sign_in" db:"-"`
}

func (Member) TableName() string { return "members" }

// Masked is m as a reader under policy may see it, with CanSignIn filled.
func (m Member) Masked(policy privacy.Policy) Member {
	m.CanSignIn = m.maySignIn()
	m.Phone, m.Email = policy.MaskPhone(m.Phone), policy.MaskEmail(m.Email)
	return m
}

// maySignIn reports whether the member has any way to sign in: a password
// with an email, a verified phone, or an outside account.
func (m Member) maySignIn() bool {
	return m.Status == StatusActive && (m.Password != "" && m.Email != "" || m.PhoneVerifiedAt != nil || m.Provider != nil)
}

func (m Member) emailVerified() bool {
	return m.EmailVerifiedAt != nil
}

// verified reports whether something vouched for the member: their email,
// a code texted to their phone, or the outside account they signed in with.
// Until then a self-registered member only sees the verify-email page.
func (m Member) verified() bool {
	return m.EmailVerifiedAt != nil || m.PhoneVerifiedAt != nil || m.Provider != nil
}
