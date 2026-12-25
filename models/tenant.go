package models

import (
	"time"

	"go.laravel.com/crypt"
)

const (
	TenantPending   = "pending"
	TenantReady     = "ready"
	TenantSuspended = "suspended"
)

type Tenant struct {
	ID                   int64                    `json:"id"`
	Code                 string                   `json:"code"`
	Name                 string                   `json:"name"`
	Status               string                   `json:"status"`
	Plan                 string                   `json:"plan" db:",default"`
	TrialEndsAt          *time.Time               `json:"trial_ends_at"`
	PlanExpiresAt        *time.Time               `json:"plan_expires_at"`
	StripeCustomerID     *string                  `json:"stripe_customer_id"`
	StripeSubscriptionID *string                  `json:"stripe_subscription_id"`
	StripeStatus         *string                  `json:"stripe_status"`
	DBDriver             string                   `json:"db_driver"`
	DatabaseURL          crypt.Encrypted[string]  `json:"-"`
	StorageConfig        *crypt.Encrypted[string] `json:"-"`
	MigratedAt           *time.Time               `json:"migrated_at"`
	SchemaVersion        *string                  `json:"schema_version"`
	Notes                *string                  `json:"notes"`
	CreatedAt            time.Time                `json:"created_at"`
	UpdatedAt            time.Time                `json:"updated_at"`
	Domains              []TenantDomain           `json:"domains,omitzero" model:"has_many"`
	Tags                 []TenantTag              `json:"tags,omitzero" model:"has_many"`
	// MigrationStatus is derived for the platform UI; it is not a column.
	MigrationStatus string `json:"migration_status,omitempty" db:"-"`
}

func (t Tenant) IsServing() bool {
	return t.Status == TenantReady
}

// StripePaid reports whether Stripe currently treats the subscription as paid,
// so operator trial/expiry dates must not drop the tenant to free and checkout
// should not open a second subscription.
func (t Tenant) StripePaid() bool {
	if t.StripeStatus == nil {
		return false
	}
	switch *t.StripeStatus {
	case "active", "trialing", "past_due":
		return true
	default:
		return false
	}
}

// Deadline is when the plan drops to free: its expiry or, with no expiry set,
// the end of its trial. Nil means no limit (including while Stripe keeps the
// subscription paid).
func (t Tenant) Deadline() *time.Time {
	if t.StripePaid() {
		return nil
	}
	if t.PlanExpiresAt != nil {
		return t.PlanExpiresAt
	}
	return t.TrialEndsAt
}

// PlanActive reports whether the tenant's paid/trial window has not expired.
func (t Tenant) PlanActive(now time.Time) bool {
	deadline := t.Deadline()
	return deadline == nil || deadline.After(now)
}

// EffectivePlan is the plan used for feature checks after expiry/trial rules.
func (t Tenant) EffectivePlan(now time.Time) string {
	if t.Plan != FreePlan && !t.PlanActive(now) {
		return FreePlan
	}
	return t.Plan
}

const (
	DomainPending  = "pending"
	DomainVerified = "verified"
)

// What a domain is set aside for; empty serves both the console and visitors.
const (
	DomainConsole = "console"
	DomainPublic  = "public"
)

type TenantDomain struct {
	ID                int64      `json:"id"`
	TenantID          int64      `json:"tenant_id"`
	Host              string     `json:"host"`
	IsPrimary         bool       `json:"is_primary"`
	Purpose           string     `json:"purpose"`
	Status            string     `json:"status" db:",default"`
	VerificationToken string     `json:"verification_token"`
	VerifiedAt        *time.Time `json:"verified_at"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
	Tenant            *Tenant    `json:"tenant,omitzero" model:"belongs_to"`
}

func (d TenantDomain) IsVerified() bool {
	return d.Status == DomainVerified
}

// TenantTag is an operator's label on a tenant, such as "vip" or "migrating".
type TenantTag struct {
	ID        int64     `json:"id"`
	TenantID  int64     `json:"tenant_id"`
	Tag       string    `json:"tag"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
