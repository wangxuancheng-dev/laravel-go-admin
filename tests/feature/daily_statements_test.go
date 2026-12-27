package feature_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/commands"
	"app/internal/i18n"
	"app/internal/module"
	"app/modules/payments"
)

const dailyFake = "dailyfake"

// registerDailyFake adds a channel whose credential names the account its
// statement comes from.
var registerDailyFake = sync.OnceFunc(func() {
	module.Register(module.Module{Name: "daily-fake", PaymentProviders: []module.PaymentProvider{{
		Name: dailyFake,
		Reconcile: func(_ context.Context, req module.PaymentReconcile) ([]module.PaymentReconcileItem, error) {
			paid := func(ref string) module.PaymentReconcileItem {
				return module.PaymentReconcileItem{Kind: "collect", ProviderRef: ref, MerchantSn: ref, Status: "paid", Amount: 1000, Currency: "cny"}
			}
			account, day := req.Params["app_id"], req.From.Format(time.DateOnly)
			switch {
			case account == "down":
				return nil, errors.New("channel is down")
			case day == yesterdayInBeijing(-1):
				return []module.PaymentReconcileItem{paid("DF-midnight")}, nil
			case account == "two":
				return []module.PaymentReconcileItem{paid("DF-shared"), paid("DF-two")}, nil
			default:
				return []module.PaymentReconcileItem{paid("DF-shared"), paid("DF-one")}, nil
			}
		},
	}}})
})

func yesterdayInBeijing(offset int) string {
	return time.Now().In(time.FixedZone("CST", 8*3600)).AddDate(0, 0, offset-1).Format(time.DateOnly)
}

func addDailyAccount(t *testing.T, ctx context.Context, account string) {
	t.Helper()
	// The demo data's Alipay credential would send the test to Alipay.
	if _, err := db.Table("payment_products").WhereEq("provider", "alipay").Delete(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table("payment_credentials").WhereEq("provider", "alipay").Delete(ctx); err != nil {
		t.Fatal(err)
	}
	sealed, err := payments.SealConfig(ctx, payments.CredentialConfig{"app_id": account})
	if err != nil {
		t.Fatal(err)
	}
	if err := model.Create(ctx, &payments.Credential{
		Name: account, Provider: dailyFake, Currency: "cny", Config: sealed, Status: payments.CredentialActive,
	}); err != nil {
		t.Fatal(err)
	}
}

func addDailyPayment(t *testing.T, ctx context.Context, ref, metadata string) {
	t.Helper()
	at, err := time.Parse(time.RFC3339, yesterdayInBeijing(0)+"T00:01:00+08:00")
	if err != nil {
		t.Fatal(err)
	}
	at = at.UTC()
	if err := model.Create(ctx, &payments.Payment{
		Provider: dailyFake, Status: payments.StatusPaid, Source: "collect", Amount: 1000, Currency: "cny",
		ProviderRef: &ref, IdempotencyKey: ref, PaidAt: &at, Metadata: metadata,
	}); err != nil {
		t.Fatal(err)
	}
}

func TestDailyStatementsAreOffUntilTurnedOn(t *testing.T) {
	t.Parallel()
	registerDailyFake()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	addDailyAccount(t, ctx, "one")

	if _, ok := commands.TaskByName("match-daily-statements"); !ok {
		t.Fatal("match-daily-statements is not scheduled")
	}
	as := client.ActingAs(&admin)
	as.Get("/admin/payments/statements").AssertProp("daily", false)
	if err := payments.MatchYesterday(ctx); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseMissing("notifications", db.Values{"type": payments.NotifyStatement})

	as.PutJSON("/admin/payments/statements/daily", map[string]any{"enabled": true}).AssertRedirect("/admin/payments/statements")
	as.Get("/admin/payments/statements").AssertProp("daily", true)
	// The statement has two payments the workspace doesn't.
	if err := payments.MatchYesterday(ctx); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("notifications", db.Values{
		"user_id": admin.ID, "type": payments.NotifyStatement,
		"title": i18n.Key("The :provider statement of :day has differences", "provider", dailyFake, "day", yesterdayInBeijing(0)),
		"href":  "/payments/statements?day=" + yesterdayInBeijing(0) + "&provider=" + dailyFake,
	})

	viewer := userWith(t, client, "viewer@example.com", "payments.view")
	client.ActingAs(&viewer).PutJSON("/admin/payments/statements/daily", map[string]any{"enabled": false}).AssertForbidden()
}

func TestDailyStatementsStayQuietWhenEverythingMatches(t *testing.T) {
	t.Parallel()
	registerDailyFake()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	addDailyAccount(t, ctx, "one")
	addDailyAccount(t, ctx, "two")
	for _, ref := range []string{"DF-shared", "DF-one", "DF-two"} {
		addDailyPayment(t, ctx, ref, "{}")
	}
	addDailyPayment(t, ctx, "DF-midnight", "{}")
	addDailyPayment(t, ctx, "DF-platform", `{"product_id":"1","product_source":"platform"}`)

	as := client.ActingAs(&admin)
	as.PutJSON("/admin/payments/statements/daily", map[string]any{"enabled": true}).AssertRedirect("/admin/payments/statements")
	as.Get("/admin/payments/statements?provider=" + dailyFake + "&day=" + yesterdayInBeijing(0)).
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("result.counts.matched", float64(3))
			props.Count("result.items", 3)
			props.Etc()
		})
	if err := payments.MatchYesterday(ctx); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseMissing("notifications", db.Values{"type": payments.NotifyStatement})

	addDailyPayment(t, ctx, "DF-lost", "{}")
	if err := payments.MatchYesterday(ctx); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("notifications", db.Values{"user_id": admin.ID, "type": payments.NotifyStatement, "body": i18n.Key("Rows to check: :n", "n", "1")})
}

func TestAStatementThatCannotBeDownloadedAlerts(t *testing.T) {
	t.Parallel()
	registerDailyFake()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	addDailyAccount(t, ctx, "down")
	client.ActingAs(&admin).PutJSON("/admin/payments/statements/daily", map[string]any{"enabled": true}).
		AssertRedirect("/admin/payments/statements")

	if err := payments.MatchYesterday(ctx); err == nil {
		t.Fatal("a failed download must fail the run")
	}
	client.AssertDatabaseHas("notifications", db.Values{
		"user_id": admin.ID, "type": payments.NotifyStatement,
		"title": i18n.Key("Couldn't match the :provider statement of :day", "provider", dailyFake, "day", yesterdayInBeijing(0)),
	})
}
