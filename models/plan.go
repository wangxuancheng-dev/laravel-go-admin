package models

import (
	"strings"
	"time"
)

// FreePlan is the plan every tenant falls back to when its plan lapses or
// can't be found; the platform can rename it but never remove it.
const FreePlan = "free"

// Pay period units for non-Stripe plan renewals. Month/quarter/year use the
// calendar (same day next period, clamped to the last day of shorter months).
const (
	PayPeriodDay     = "day"
	PayPeriodMonth   = "month"
	PayPeriodQuarter = "quarter"
	PayPeriodYear    = "year"
)

// Tiers are the built-in plans modules declare their defaults for. Every plan
// starts from one of them.
var Tiers = []string{"free", "pro", "enterprise"}

// Plan is a plan tenants can be on, kept on the platform database.
type Plan struct {
	ID   int64  `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
	// Tier picks the module defaults the plan keeps for any feature or limit
	// the platform hasn't set for it.
	Tier string `json:"tier"`
	// StripePrice is the Stripe price a subscription to the plan is billed at.
	StripePrice string `json:"stripe_price"`
	// PayAmount is the price, in whole PayCurrency units, of one PayPeriodUnit ×
	// PayDays period when a tenant pays with a payment product instead of
	// Stripe; 0 means the plan can't be bought that way.
	PayAmount     int64  `json:"pay_amount" db:",default"`
	PayCurrency   string `json:"pay_currency" db:",default"`
	PayPeriodUnit string `json:"pay_period_unit" db:",default"`
	// PayDays is the period count for PayPeriodUnit (days, months, quarters,
	// or years)—not a fixed 30-day conversion when the unit is month.
	PayDays int `json:"pay_days" db:",default"`
	// SelfServe offers the plan to tenants at checkout.
	SelfServe bool      `json:"self_serve"`
	Sort      int       `json:"sort"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// NormalizePayPeriodUnit returns a known unit, defaulting to day.
func NormalizePayPeriodUnit(unit string) string {
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case PayPeriodMonth:
		return PayPeriodMonth
	case PayPeriodQuarter:
		return PayPeriodQuarter
	case PayPeriodYear:
		return PayPeriodYear
	default:
		return PayPeriodDay
	}
}

// PayPeriod returns the plan's renewal unit and count. Calendar units are
// always one period; day defaults to 30 when unset.
func (p Plan) PayPeriod() (unit string, count int) {
	unit = NormalizePayPeriodUnit(p.PayPeriodUnit)
	if unit != PayPeriodDay {
		return unit, 1
	}
	if p.PayDays <= 0 {
		return unit, 30
	}
	return unit, p.PayDays
}

// ExtendPayPeriod advances start by count units. Months/quarters/years keep
// the calendar day when possible (31 Jan → 28/29 Feb, not +30 days).
func ExtendPayPeriod(start time.Time, unit string, count int) time.Time {
	if count < 1 {
		count = 1
	}
	switch NormalizePayPeriodUnit(unit) {
	case PayPeriodMonth:
		return addCalendarMonths(start, count)
	case PayPeriodQuarter:
		return addCalendarMonths(start, count*3)
	case PayPeriodYear:
		return addCalendarMonths(start, count*12)
	default:
		return start.AddDate(0, 0, count)
	}
}

func addCalendarMonths(t time.Time, months int) time.Time {
	year, month, day := t.Date()
	hour, min, sec := t.Clock()
	total := int(month) - 1 + months
	year += total / 12
	monthIndex := total % 12
	if monthIndex < 0 {
		monthIndex += 12
		year--
	}
	targetMonth := time.Month(monthIndex + 1)
	last := time.Date(year, targetMonth+1, 0, 0, 0, 0, 0, t.Location()).Day()
	if day > last {
		day = last
	}
	return time.Date(year, targetMonth, day, hour, min, sec, t.Nanosecond(), t.Location())
}
