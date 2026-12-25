package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/internal/metering"
	"app/models"
)

func TestDashboardChartsSignupsAndAPIRequestsByDay(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	users, err := model.Query[models.User]().Count(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		metering.Hit(ctx, "api")
	}

	page := client.ActingAs(&admin).Get("/admin/dashboard").AssertOK().
		AssertDeferred("trends").
		AssertPropMissing("trends")

	today := date.Now(ctx).UTC().Format(time.DateOnly)
	page.LoadDeferredProps().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("trends.signups", 30)
		props.Equals("trends.signups.29.day", today)
		props.Equals("trends.signups.29.value", users)
		props.Equals("trends.signups.0.value", 0)
		props.Count("trends.api", metering.KeepDays)
		props.Equals("trends.api.13.value", 3)
		props.Etc()
	})
}

func TestDashboardLeavesAPIChartToUsageViewers(t *testing.T) {
	t.Parallel()
	client, editor := seeded(t, "demo@example.com")

	client.ActingAs(&editor).Get("/admin/dashboard").AssertOK().
		LoadDeferredProps().
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("trends.signups", 30)
			props.Missing("trends.api")
			props.Etc()
		})
}
