package feature_test

import (
	"net/url"
	"strconv"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/features"
	"app/models"
	"app/modules/payments"
)

func TestExtendPayPeriodUsesCalendarMonths(t *testing.T) {
	t.Parallel()
	if unit, count := (models.Plan{PayPeriodUnit: models.PayPeriodMonth, PayDays: 30}).PayPeriod(); unit != models.PayPeriodMonth || count != 1 {
		t.Fatalf("month plan period = %s×%d, want month×1", unit, count)
	}
	start := time.Date(2026, 1, 15, 12, 30, 0, 0, time.UTC)
	if got := models.ExtendPayPeriod(start, models.PayPeriodMonth, 1); !got.Equal(time.Date(2026, 2, 15, 12, 30, 0, 0, time.UTC)) {
		t.Fatalf("15 Jan + 1 month = %v", got)
	}
	// Shorter months clamp to the last day instead of spilling into March.
	endOfJan := time.Date(2026, 1, 31, 9, 0, 0, 0, time.UTC)
	if got := models.ExtendPayPeriod(endOfJan, models.PayPeriodMonth, 1); !got.Equal(time.Date(2026, 2, 28, 9, 0, 0, 0, time.UTC)) {
		t.Fatalf("31 Jan + 1 month = %v, want 28 Feb", got)
	}
	if got := models.ExtendPayPeriod(endOfJan, models.PayPeriodQuarter, 1); !got.Equal(time.Date(2026, 4, 30, 9, 0, 0, 0, time.UTC)) {
		t.Fatalf("31 Jan + 1 quarter = %v, want 30 Apr", got)
	}
	if got := models.ExtendPayPeriod(start, models.PayPeriodYear, 1); !got.Equal(time.Date(2027, 1, 15, 12, 30, 0, 0, time.UTC)) {
		t.Fatalf("15 Jan + 1 year = %v", got)
	}
	if got := models.ExtendPayPeriod(start, models.PayPeriodDay, 45); !got.Equal(start.AddDate(0, 0, 45)) {
		t.Fatalf("45 days = %v", got)
	}
}

func TestBillingRenewsWithCalendarMonthPeriod(t *testing.T) {
	t.Parallel()
	registerFakePay()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	client.FreezeSecond()
	tenant := provisionAcme(t, client)
	onPlan(t, client, &tenant, "free")
	// Stale pay_days=30 from the old day-based default must not become 30 months.
	if _, err := db.Table("plans").Where("slug", "=", "pro").Update(client.Context(), db.Values{
		"self_serve": true, "pay_amount": 100, "pay_currency": "VND",
		"pay_period_unit": models.PayPeriodMonth, "pay_days": 30,
	}); err != nil {
		t.Fatal(err)
	}
	features.Invalidate(client.Context())
	product := seedFakePayProduct(t, client, payments.ScopeBilling)
	acme := acmeOwner(t, client)

	acme.Get(acmeURL+"/admin/billing").AssertOK().
		AssertProp("pay_options.0.period_unit", "month").
		AssertProp("pay_options.0.days", 1)

	payBilling(t, acme, client, product.ID)
	renewed := acmeTenant(t, client)
	now := date.Now(client.Context())
	want := models.ExtendPayPeriod(now, models.PayPeriodMonth, 1)
	if renewed.PlanExpiresAt == nil || !renewed.PlanExpiresAt.Equal(want) {
		t.Fatalf("expires %v, want calendar month %v", renewed.PlanExpiresAt, want)
	}

	firstExpiry := *renewed.PlanExpiresAt
	payBilling(t, acme, client, product.ID)
	again := acmeTenant(t, client)
	if want := models.ExtendPayPeriod(firstExpiry, models.PayPeriodMonth, 1); !again.PlanExpiresAt.Equal(want) {
		t.Fatalf("stacked expires %v, want %v", again.PlanExpiresAt, want)
	}
}

func TestPlanFormForcesOneCalendarPeriod(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	as := client.ActingAs(&admin)
	plan, err := model.Query[models.Plan]().Where("slug", "=", "pro").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	path := platformURL + "/platform/plans/" + strconv.FormatInt(plan.ID, 10)
	as.Put(path, url.Values{
		"name": {"Pro"}, "sort": {"20"}, "self_serve": {"1"},
		"pay_amount": {"100"}, "pay_currency": {"VND"},
		"pay_period_unit": {"month"}, "pay_days": {"30"},
	}).AssertRedirect("/platform/plans")
	client.AssertDatabaseHas("plans", db.Values{
		"slug": "pro", "pay_period_unit": "month", "pay_days": 1,
	})
}
