package feature_test

import (
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"go.laravel.com/webtest"

	"app/actions"
	"app/actions/tenants"
	"app/internal/i18n"
	"app/internal/metering"
	"app/internal/module"
	"app/internal/tenancy"
	"app/jobs"
	"app/models"
	"app/modules/billing"
)

func tenantPath(tenant models.Tenant) string {
	return platformURL + "/platform/tenants/" + strconv.FormatInt(tenant.ID, 10)
}

func TestFailedOperationsCanBeRetried(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	queued := queuetest.New(client)
	backup := "acme-20260101.sqlite"
	failed := models.TenantOperation{
		TenantID: tenant.ID, TenantCode: tenant.Code, Kind: models.OperationRestore,
		Status: models.OperationFailed, Backup: &backup,
	}
	succeeded := models.TenantOperation{
		TenantID: tenant.ID, TenantCode: tenant.Code, Kind: models.OperationMigrate, Status: models.OperationSucceeded,
	}
	for _, op := range []*models.TenantOperation{&failed, &succeeded} {
		if err := model.Create(client.Context(), op); err != nil {
			t.Fatal(err)
		}
	}
	as := client.ActingAs(&admin).From(platformURL + "/platform/operations?status=failed")
	retry := func(op models.TenantOperation) string {
		return platformURL + "/platform/operations/" + strconv.FormatInt(op.ID, 10) + "/retry"
	}

	as.Post(retry(failed), url.Values{}).AssertRedirect(platformURL+"/platform/operations?status=failed").
		AssertFlash("error", "Suspend the tenant first.")

	if err := tenants.SetStatus(client.Context(), &tenant, models.TenantSuspended); err != nil {
		t.Fatal(err)
	}
	as.Post(retry(failed), url.Values{}).AssertFlash("status", "Operation queued.")
	client.AssertDatabaseHas("tenant_operations", db.Values{
		"kind": models.OperationRestore, "status": models.OperationQueued, "backup": backup,
	})
	queued.AssertPushedTimes[jobs.RunTenantOperation](1)

	as.Post(retry(failed), url.Values{}).AssertFlash("error", "Another operation on this tenant hasn't finished yet.")
	as.Post(retry(succeeded), url.Values{}).AssertStatus(409)
}

func TestOperationsHistoryFiltersAcrossTenants(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn)
	for i, op := range []models.TenantOperation{
		{TenantID: 1, TenantCode: "acme", Kind: models.OperationBackup, Status: models.OperationFailed},
		{TenantID: 2, TenantCode: "globex", Kind: models.OperationBackup, Status: models.OperationFailed},
		{TenantID: 2, TenantCode: "globex", Kind: models.OperationMigrate, Status: models.OperationSucceeded},
	} {
		op.OperatorName = "op" + strconv.Itoa(i)
		if err := model.Create(client.Context(), &op); err != nil {
			t.Fatal(err)
		}
	}

	client.ActingAs(&admin).Get(platformURL + "/platform/operations?status=failed&q=glob").AssertOK().
		AssertInertia("platform/operations/Index").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("operations.data", 1)
			props.Equals("operations.data.0.tenant_code", "globex")
			props.Equals("operations.data.0.kind", models.OperationBackup)
			props.Missing("operations.total")
			props.Etc()
		})
}

func TestSuspendedTenantCanMoveToAnotherDatabase(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	ctx := client.Context()
	path := tenantPath(tenant)
	as := client.ActingAs(&admin)

	copyPath := tenancy.StoragePath(ctx, "tenants", "acme-failover.sqlite")
	if err := tenancy.PoolFrom(ctx).CloseAll(); err != nil {
		t.Fatal(err)
	}
	copyFile(t, tenancy.StoragePath(ctx, "tenants", "acme.sqlite"), copyPath)
	target := "sqlite:" + filepath.ToSlash(copyPath)

	as.Put(path+"/database", url.Values{"database_url": {target}}).AssertStatus(409)

	if err := tenants.SetStatus(ctx, &tenant, models.TenantSuspended); err != nil {
		t.Fatal(err)
	}
	missing := "sqlite:" + filepath.ToSlash(tenancy.StoragePath(ctx, "tenants", "nowhere.sqlite"))
	as.Put(path+"/database", url.Values{"database_url": {missing}}).AssertInvalid("database_url")
	if _, err := os.Stat(tenancy.StoragePath(ctx, "tenants", "nowhere.sqlite")); !os.IsNotExist(err) {
		t.Fatal("checking a missing SQLite database created it")
	}

	as.Put(path+"/database", url.Values{"database_url": {target}}).AssertRedirect(path).
		AssertFlash("status", "Tenant database changed.")
	moved := findTenant(t, client, "acme")
	if moved.DatabaseURL.Value != target {
		t.Fatalf("database url = %q, want %q", moved.DatabaseURL.Value, target)
	}
	acme, err := tenancy.Enter(ctx, moved)
	if err != nil {
		t.Fatal(err)
	}
	if ok, _ := model.Query[models.User]().Where("email", "=", "owner@acme.test").Exists(acme); !ok {
		t.Fatal("the new database should serve the tenant's users")
	}
}

func TestTenantDatabaseChangeRefusesAnotherTenantsDatabase(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	acme := provisionAcme(t, client)
	ctx := client.Context()
	as := client.ActingAs(&admin)

	as.PostJSON(platformURL+"/platform/tenants", map[string]any{
		"code": "globex", "name": "Globex", "domains": []string{"globex.example.org"},
		"admin_name": "Owner", "admin_email": "owner@globex.test", "admin_password": "GlobexSecret1",
	}).AssertRedirect(platformURL + "/platform/tenants/2")
	globex := findTenant(t, client, "globex")

	if err := tenants.SetStatus(ctx, &globex, models.TenantSuspended); err != nil {
		t.Fatal(err)
	}
	acmeDSN := acme.DatabaseURL.Value
	as.Put(tenantPath(globex)+"/database", url.Values{"database_url": {acmeDSN}}).
		AssertInvalid("database_url")
}

func TestPlanDatesLastThroughTheChosenDay(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	path := tenantPath(tenant)
	as := client.ActingAs(&admin)

	as.Put(path+"/plan", url.Values{
		"plan": {"pro"}, "trial_ends_at": {"2026-12-31"}, "plan_expires_at": {"2027-01-31"}, "tz": {"Asia/Shanghai"},
	}).AssertRedirect(path)
	saved := findTenant(t, client, "acme")
	if want := time.Date(2026, 12, 31, 16, 0, 0, 0, time.UTC); saved.TrialEndsAt == nil || !saved.TrialEndsAt.Equal(want) {
		t.Fatalf("trial ends %v, want %v", saved.TrialEndsAt, want)
	}
	if want := time.Date(2027, 1, 31, 16, 0, 0, 0, time.UTC); saved.PlanExpiresAt == nil || !saved.PlanExpiresAt.Equal(want) {
		t.Fatalf("plan expires %v, want %v", saved.PlanExpiresAt, want)
	}

	as.Put(path+"/plan", url.Values{"plan": {"pro"}, "trial_ends_at": {"31/12/2026"}}).AssertInvalid("trial_ends_at")
	as.Put(path+"/plan", url.Values{"plan": {"pro"}, "trial_ends_at": {"2026-12-31"}, "tz": {"Mars/Olympus"}}).AssertInvalid("tz")
	as.Put(path+"/plan", url.Values{"plan": {"pro"}, "trial_ends_at": {" "}, "plan_expires_at": {"  "}}).AssertRedirect(path)
	client.AssertDatabaseHas("tenants", db.Values{"id": tenant.ID, "trial_ends_at": nil, "plan_expires_at": nil})
}

func TestTenantNotesAndTagsAreSearchable(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	other := models.Tenant{Code: "globex", Name: "Globex", Status: models.TenantReady, DatabaseURL: crypt.NewEncrypted("unused")}
	if err := model.Create(client.Context(), &other); err != nil {
		t.Fatal(err)
	}
	as := client.ActingAs(&admin)

	as.PutJSON(tenantPath(tenant), map[string]any{
		"name":  "Acme",
		"notes": "Moving to the Frankfurt cluster.",
		"tags":  []string{"VIP", " migrating ", "vip"},
	}).AssertRedirect(tenantPath(tenant))
	client.AssertDatabaseCount("tenant_tags", 2)
	client.AssertDatabaseHas("tenants", db.Values{"id": tenant.ID, "notes": "Moving to the Frankfurt cluster."})

	as.Get(platformURL + "/platform/tenants?tag=VIP").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("tenants.data", 1)
		props.Equals("tenants.data.0.code", "acme")
		props.Equals("tenants.data.0.tags.1.tag", "migrating")
		props.Equals("tenants.total", 1)
		props.Etc()
	})
	as.Get(platformURL + "/platform/tenants?q=acm").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("tenants.data", 1).First("tenants.data", func(row *webtest.JSON) {
			row.Equals("code", "acme").Etc()
		})
	})
	as.Get(platformURL+"/platform/tenants").AssertPropMissing("all_tags").
		ReloadOnly("all_tags").
		AssertProp("all_tags", []string{"VIP", "migrating"})

	as.PutJSON(tenantPath(tenant), map[string]any{"name": "Acme", "tags": []string{}}).AssertRedirect(tenantPath(tenant))
	client.AssertDatabaseCount("tenant_tags", 0)
	client.AssertDatabaseHas("tenants", db.Values{"id": tenant.ID, "notes": nil})
}

func copyFile(t *testing.T, from, to string) {
	t.Helper()
	data, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(to, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDashboardRanksTenantsByAPICalls(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	ctx := client.Context()
	acme := provisionAcme(t, client)
	globex, err := tenants.Create(ctx, tenants.Input{
		Code:  "globex",
		Name:  "Globex",
		Admin: actions.UserInput{Name: "Owner", Email: "owner@globex.test", Password: "GlobexSecret1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for tenant, calls := range map[*models.Tenant]int{&acme: 3, &globex: 5} {
		if err := model.Update(ctx, tenant, db.Values{"plan": "enterprise"}); err != nil {
			t.Fatal(err)
		}
		tenant.Plan = "enterprise"
		tenantCtx, err := tenancy.Enter(ctx, *tenant)
		if err != nil {
			t.Fatal(err)
		}
		for range calls {
			metering.Hit(tenantCtx, "api")
		}
	}
	stale := models.TenantUsage{TenantID: acme.ID, Day: "2020-01-01", APICalls: 99}
	if err := model.Create(ctx, &stale); err != nil {
		t.Fatal(err)
	}

	for range 2 {
		if err := metering.RollUp(ctx); err != nil {
			t.Fatal(err)
		}
	}
	client.AssertDatabaseCount("tenant_usage", 2)
	client.AssertDatabaseHas("tenant_usage", db.Values{"tenant_id": globex.ID, "api_calls": 5})

	page := client.ActingAs(&admin).Get(platformURL + "/platform/dashboard").AssertOK().
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("top_usage", 2)
			props.Equals("top_usage.0.code", "globex")
			props.Equals("top_usage.0.calls", 5)
			props.Equals("top_usage.1.code", "acme")
			props.Equals("usage_days", 7)
			props.Etc()
		}).
		AssertDeferred("trends")

	today := date.Now(ctx).UTC().Format(time.DateOnly)
	page.LoadDeferredProps().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("trends.api", 30)
		props.Equals("trends.api.29.day", today)
		props.Equals("trends.api.29.value", 8)
		props.Equals("trends.api.0.value", 0)
		props.Count("trends.tenants", 30)
		props.Equals("trends.tenants.29.value", 2)
		props.Etc()
	})
}

func TestTenantListExportsWithItsFilters(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn)
	ctx := client.Context()
	customer := "cus_123"
	for _, tenant := range []models.Tenant{
		{Code: "acme", Name: "=Acme", Status: models.TenantReady, Plan: "pro", DatabaseURL: crypt.NewEncrypted("unused"), StripeCustomerID: &customer},
		{Code: "globex", Name: "Globex", Status: models.TenantSuspended, DatabaseURL: crypt.NewEncrypted("unused")},
	} {
		if err := model.Create(ctx, &tenant); err != nil {
			t.Fatal(err)
		}
		if tenant.Code == "acme" {
			if err := model.Create(ctx, &models.TenantTag{TenantID: tenant.ID, Tag: "vip"}); err != nil {
				t.Fatal(err)
			}
		}
	}

	body := client.ActingAs(&admin).Get(platformURL + "/platform/tenants/export?tag=vip").AssertOK().Body
	if !strings.HasPrefix(body, "id,code,name,status,migration_status,plan,") {
		t.Fatalf("missing CSV header: %s", body)
	}
	if !strings.Contains(body, ",acme,'=Acme,ready,") || !strings.Contains(body, ",pro,") || !strings.Contains(body, "cus_123") {
		t.Fatalf("acme should be exported with its formula-like name quoted: %s", body)
	}
	if strings.Contains(body, "globex") {
		t.Fatalf("the tag filter should leave globex out: %s", body)
	}
}

func TestOperatorsCanProbeATenantDatabase(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	path := tenantPath(tenant)
	as := client.ActingAs(&admin)

	as.Post(path+"/probe", url.Values{}).AssertRedirect(path).AssertFlashMissing("error")
	as.Get(path).AssertProp("stripe_url", "")

	broken := "sqlite:" + filepath.ToSlash(tenancy.StoragePath(client.Context(), "tenants", "gone.sqlite"))
	customer := "cus_9"
	if err := model.Update(client.Context(), &tenant, db.Values{"database_url": broken, "stripe_customer_id": customer}); err != nil {
		t.Fatal(err)
	}
	as.Post(path+"/probe", url.Values{}).AssertRedirect(path).
		AssertFlash("error", "The database can't be reached or holds no tenant schema. The details are in the server log.")
	as.Get(path).AssertProp("stripe_url", "https://dashboard.stripe.com/customers/cus_9")
}

func TestResumeRefusesWhenTheTenantDatabaseIsUnusable(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	path := tenantPath(tenant)
	as := client.ActingAs(&admin)

	as.Post(path+"/suspension", nil).AssertRedirect(path)
	broken := "sqlite:" + filepath.ToSlash(tenancy.StoragePath(client.Context(), "tenants", "gone.sqlite"))
	if err := model.Update(client.Context(), &tenant, db.Values{"database_url": broken}); err != nil {
		t.Fatal(err)
	}

	as.Delete(path+"/suspension").AssertRedirect(path).
		AssertFlash("error", "The database can't be reached or holds no tenant schema. Fix it or probe again before resuming.")
	client.AssertDatabaseHas("tenants", db.Values{"id": tenant.ID, "status": models.TenantSuspended})
}

func TestFailedOperationsNotifyTenantManagers(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	ctx := client.Context()
	tenant := provisionAcme(t, client)
	viewer := userWith(t, client, "viewer@example.com", "platform.tenants.view")
	if err := tenants.SetStatus(ctx, &tenant, models.TenantSuspended); err != nil {
		t.Fatal(err)
	}
	missing := "acme-19990101.sqlite"
	op := models.TenantOperation{
		TenantID: tenant.ID, TenantCode: tenant.Code, Kind: models.OperationRestore,
		Status: models.OperationQueued, Backup: &missing,
	}
	if err := model.Create(ctx, &op); err != nil {
		t.Fatal(err)
	}

	queuetest.Attempt(t, ctx, jobs.RunTenantOperation{OperationID: op.ID}).AssertSucceeded()

	client.AssertDatabaseHas("tenant_operations", db.Values{"id": op.ID, "status": models.OperationFailed})
	client.AssertDatabaseHas("notifications", db.Values{
		"user_id": admin.ID, "type": models.NotifyOperationFailed, "title": i18n.Key("Tenant operation failed"),
	})
	client.AssertDatabaseMissing("notifications", db.Values{"user_id": viewer.ID})
}

func TestOnlyThePlatformOffersOperationAlerts(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	provisionAcme(t, client)
	as := client.ActingAs(&admin)

	as.Get(platformURL + "/platform/notifications/preferences").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("preferences", 11)
		props.Equals("preferences.0.event", models.NotifyOperationFailed)
		props.Etc()
	})
	as.Put(platformURL+"/platform/notifications/preferences", url.Values{
		"event": {models.NotifyOperationFailed}, "mail": {"0"}, "in_app": {"1"},
	}).AssertRedirect("/platform/notifications/preferences")

	owner := client.NewBrowser()
	owner.Post(acmeURL+"/login", url.Values{"email": {"owner@acme.test"}, "password": {"AcmeSecret1"}}).
		AssertRedirect(acmeURL + "/admin/dashboard")
	owner.Get(acmeURL+"/admin/notifications/preferences").AssertProp("events", module.Notifications(module.Tenant))
	owner.Put(acmeURL+"/admin/notifications/preferences", url.Values{"event": {models.NotifyOperationFailed}}).
		AssertInvalid("event")
}

func TestTenantsCanBeFilteredByWhenTheirPlanEnds(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn)
	now := date.Now(client.Context()).UTC()
	soon, later, past := now.Add(3*24*time.Hour), now.Add(20*24*time.Hour), now.Add(-time.Hour)
	for _, tenant := range []models.Tenant{
		{Code: "acme", Plan: "pro", TrialEndsAt: &soon},
		{Code: "globex", Plan: "pro", PlanExpiresAt: &later, TrialEndsAt: &soon},
		{Code: "initech", Plan: "pro", PlanExpiresAt: &past},
		{Code: "hooli", Plan: "free", TrialEndsAt: &soon},
	} {
		tenant.Name, tenant.Status, tenant.DatabaseURL = tenant.Code, models.TenantReady, crypt.NewEncrypted("unused")
		if err := model.Create(client.Context(), &tenant); err != nil {
			t.Fatal(err)
		}
	}
	as := client.ActingAs(&admin)

	expect := func(ending string, codes ...string) {
		t.Helper()
		// Newest-first cursor order: later inserts appear first within the filter.
		as.Get(platformURL + "/platform/tenants?ending=" + ending).AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("tenants.data", len(codes))
			for i, code := range codes {
				props.Equals("tenants.data."+strconv.Itoa(i)+".code", code)
			}
			props.Etc()
		})
	}
	expect("7", "acme")
	expect("30", "globex", "acme")
	expect("expired", "initech")
	as.Get(platformURL + "/platform/tenants?ending=90").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("ending", "").Count("tenants.data", 4).Etc()
	})
	as.Get(platformURL+"/platform/dashboard").AssertProp("stats.ending", 1)
}

func TestOperatorsAndTenantBillingManagersHearBeforeAPlanEnds(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	ctx := client.Context()
	acme := provisionAcme(t, client)
	hour := date.Now(ctx).UTC().Truncate(time.Hour)
	inAWeek, tomorrow, inThreeDays := hour.Add(7*24*time.Hour-2*time.Hour), hour.Add(12*time.Hour), hour.Add(3*24*time.Hour)
	if err := model.Update(ctx, &acme, db.Values{"plan": "pro", "trial_ends_at": inAWeek}); err != nil {
		t.Fatal(err)
	}
	for _, tenant := range []models.Tenant{
		{Code: "globex", Status: models.TenantPending, Plan: "pro", PlanExpiresAt: &tomorrow},
		{Code: "initech", Status: models.TenantReady, Plan: "pro", PlanExpiresAt: &inThreeDays},
	} {
		tenant.Name, tenant.DatabaseURL = tenant.Code, crypt.NewEncrypted("unused")
		if err := model.Create(ctx, &tenant); err != nil {
			t.Fatal(err)
		}
	}

	if err := billing.RemindEndingPlans(ctx); err != nil {
		t.Fatal(err)
	}

	at := func(deadline time.Time) string { return deadline.Format("2006-01-02 15:04") + " UTC" }
	client.AssertDatabaseHas("notifications", db.Values{
		"user_id": admin.ID, "type": models.NotifyPlanEnding,
		"body": i18n.Key("The :plan trial of :name (:code) ends on :date.", "plan", "pro", "name", "Acme", "code", "acme", "date", at(inAWeek)),
	})
	client.AssertDatabaseHas("notifications", db.Values{
		"user_id": admin.ID, "body": i18n.Key("The :plan plan of :name (:code) ends on :date.", "plan", "pro", "name", "globex", "code", "globex", "date", at(tomorrow)),
	})
	client.AssertDatabaseCount("notifications", 2)

	tenantCtx, err := tenancy.Enter(ctx, findTenant(t, client, "acme"))
	if err != nil {
		t.Fatal(err)
	}
	notes, err := model.Query[models.Notification]().Where("type", "=", models.NotifyPlanEnding).Get(tenantCtx)
	if err != nil {
		t.Fatal(err)
	}
	if want := "Your pro trial ends on " + at(inAWeek) + ". Renew to keep its features."; len(notes) != 1 || notes[0].Body.String() != want {
		t.Fatalf("tenant notifications %+v, want one saying %q", notes, want)
	}
}
