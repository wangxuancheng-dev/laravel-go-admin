package feature_test

import (
	"net/url"
	"slices"
	"strconv"
	"testing"
	"time"

	"go.laravel.com/auth/social"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"go.laravel.com/storage"

	"app/actions"
	"app/internal/features"
	"app/internal/tenancy"
	"app/jobs"
	"app/models"
	"app/modules/dictionaries"
	"app/oplog"
	"app/tests"
)

func TestDictionariesCRUD(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)

	as.Post("/admin/dictionaries", url.Values{
		"code": {"priority"}, "name": {"Priority"},
	})
	client.AssertDatabaseHas("dictionaries", db.Values{"code": "priority"})

	dict, err := model.Query[dictionaries.Dictionary]().Where("code", "=", "priority").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	as.Post("/admin/dictionaries/"+strconv.FormatInt(dict.ID, 10)+"/items", url.Values{
		"label": {"High"}, "value": {"high"}, "sort": {"1"}, "enabled": {"1"},
	}).AssertRedirect("/admin/dictionaries/" + strconv.FormatInt(dict.ID, 10))

	items, err := dictionaries.ItemsByCode(client.Context(), "priority")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Value != "high" {
		t.Fatalf("items: %#v", items)
	}

	// Every write drops the cached list, so readers see it at once.
	item := items[0]
	itemPath := "/admin/dictionaries/" + strconv.FormatInt(dict.ID, 10) + "/items/" + strconv.FormatInt(item.ID, 10)
	as.Put(itemPath, url.Values{"label": {"Urgent"}, "value": {"urgent"}, "sort": {"1"}, "enabled": {"1"}}).
		AssertRedirect("/admin/dictionaries/" + strconv.FormatInt(dict.ID, 10))
	if items, _ := dictionaries.ItemsByCode(client.Context(), "priority"); len(items) != 1 || items[0].Value != "urgent" {
		t.Fatalf("after update: %#v", items)
	}

	// An item is only reachable under its own dictionary.
	as.Post("/admin/dictionaries", url.Values{"code": {"size"}, "name": {"Size"}})
	other, err := model.Query[dictionaries.Dictionary]().Where("code", "=", "size").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	as.Delete("/admin/dictionaries/" + strconv.FormatInt(other.ID, 10) + "/items/" + strconv.FormatInt(item.ID, 10)).AssertNotFound()

	as.Delete(itemPath).AssertRedirect("/admin/dictionaries/" + strconv.FormatInt(dict.ID, 10))
	if items, _ := dictionaries.ItemsByCode(client.Context(), "priority"); len(items) != 0 {
		t.Fatalf("after trash: %#v", items)
	}
}

func TestLoginSecurityAllowlist(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin).WithIP("127.0.0.1")
	as.Get("/admin/login-security").AssertOK().AssertInertia("admin/security/Login")
	as.Put("/admin/login-security", url.Values{
		"min_password_length": {"10"},
		"lockout_attempts":    {"3"},
		"lockout_minutes":     {"2"},
		"session_max_days":    {"30"},
		"operation_days":      {"60"},
		"security_days":       {"180"},
	}).AssertRedirect("/admin/login-security")
	client.AssertDatabaseHas("settings", db.Values{"key": "login_session_max_days", "value": "30"})
	as.Post("/admin/login-security/allowlist", url.Values{
		"cidr": {"127.0.0.1"}, "note": {"tests"},
	}).AssertRedirect("/admin/login-security")
	client.AssertDatabaseHas("ip_allowlist_entries", db.Values{"cidr": "127.0.0.1"})
}

func TestImportUsersJob(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	job := models.ImportJob{UserID: admin.ID, Kind: models.ImportKindUsers, Status: models.ImportQueued}
	if err := model.Create(ctx, &job); err != nil {
		t.Fatal(err)
	}
	name := "import-users-" + strconv.FormatInt(job.ID, 10) + ".csv"
	csv := "\ufeffname,email,password\nImport User,import-user@example.com,Import123\n"
	if err := storage.Use("local").Put(ctx, tenancy.FilePath(ctx, "imports/"+name), []byte(csv)); err != nil {
		t.Fatal(err)
	}
	if err := model.Update(ctx, &job, db.Values{"path": name}); err != nil {
		t.Fatal(err)
	}

	queuetest.Attempt(t, ctx, jobs.ImportUsers{ImportID: job.ID}).AssertSucceeded()
	client.AssertDatabaseHas("users", db.Values{"name": "Import User", "email": "import-user@example.com"})
}

func TestImportUsersJobRejectsTooManyRows(t *testing.T) {
	restore := jobs.SetMaxUsersCSVRowsForTest(2)
	t.Cleanup(restore)

	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	job := models.ImportJob{UserID: admin.ID, Kind: models.ImportKindUsers, Status: models.ImportQueued}
	if err := model.Create(ctx, &job); err != nil {
		t.Fatal(err)
	}
	name := "import-users-" + strconv.FormatInt(job.ID, 10) + ".csv"
	csv := "name,email,password\n" +
		"A,a@example.com,Password123\n" +
		"B,b@example.com,Password123\n" +
		"C,c@example.com,Password123\n"
	if err := storage.Use("local").Put(ctx, tenancy.FilePath(ctx, "imports/"+name), []byte(csv)); err != nil {
		t.Fatal(err)
	}
	if err := model.Update(ctx, &job, db.Values{"path": name}); err != nil {
		t.Fatal(err)
	}

	queuetest.Attempt(t, ctx, jobs.ImportUsers{ImportID: job.ID}).AssertFailed()
	client.AssertDatabaseHas("import_jobs", db.Values{"id": job.ID, "status": models.ImportFailed})
	client.AssertDatabaseMissing("users", db.Values{"email": "c@example.com"})
}

func TestSaveMatrixReadsPlansInsideItsTransaction(t *testing.T) {
	t.Parallel()
	client := tests.New(t)
	ctx := client.Context()
	now := time.Now().UTC()
	if err := db.Table("plans").Insert(ctx, db.Values{
		"slug": "team", "name": "Team", "tier": "pro",
		"self_serve": true, "sort": 25, "created_at": now, "updated_at": now,
	}); err != nil {
		t.Fatal(err)
	}
	features.Invalidate(ctx)
	if err := features.SaveMatrix(ctx, map[string][]string{
		"free": {"articles"}, "pro": {"articles"}, "enterprise": {"articles"}, "team": {"articles"},
	}); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("plan_entitlements", db.Values{"plan": "team", "feature": "articles", "enabled": true})
}

func TestEntitlementsDefaults(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	features.Invalidate(client.Context())
	features.EnsureLoaded(client.Context())

	// The modules declare the defaults. Plugins' features (custom_mail) are
	// checked by their own modules' tests, so removing one leaves this alone.
	want := map[string][]string{
		"free":       {"api", "articles", "tasks", "dictionaries", "members"},
		"pro":        {"api", "webhooks", "backups", "articles", "tasks", "media_protect", "dictionaries", "members"},
		"enterprise": {"api", "webhooks", "backups", "sso", "ip_allowlist", "articles", "tasks", "media_protect", "dictionaries", "members"},
	}
	known := slices.Concat(want["free"], want["pro"], want["enterprise"])
	for plan, slugs := range want {
		got := slices.DeleteFunc(features.FeaturesFor(client.Context(), plan), func(slug string) bool { return !slices.Contains(known, slug) })
		slices.Sort(got)
		slices.Sort(slugs)
		if !slices.Equal(got, slugs) {
			t.Fatalf("plan %s: got %v, want %v", plan, got, slugs)
		}
	}

	matrix := map[string][]string{
		"free":       {"articles", "nonsense"},
		"pro":        {"articles", "api", "backups"},
		"enterprise": {"articles", "api", "backups"},
	}
	if err := features.SaveMatrix(client.Context(), matrix); err != nil {
		t.Fatal(err)
	}
	if features.PlanHas(client.Context(), "free", "api") {
		t.Fatal("free should not include api after save")
	}
	if features.PlanHas(client.Context(), "free", "nonsense") {
		t.Fatal("a feature no module declares was saved")
	}
}

func TestSecurityLogsQueueExport(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	client.ActingAs(&admin).Post("/admin/security-logs/exports", url.Values{}).AssertRedirect("/admin/exports")
	client.AssertDatabaseHas("exports", db.Values{
		"user_id": admin.ID, "kind": models.ExportKindSecurityLogs,
	})
}

func TestAPIClientKeyRotation(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	plain, issued, err := actions.IssueAPIClient(client.Context(), &admin.ID, "Rotate me", "*", "")
	if err != nil {
		t.Fatal(err)
	}
	_ = plain
	client.ActingAs(&admin).Post("/admin/api-clients/"+strconv.FormatInt(issued.ID, 10)+"/rotate", url.Values{}).
		AssertRedirect("/admin/api-clients")
	fresh, err := model.Query[models.APIClient]().Find(client.Context(), issued.ID)
	if err != nil {
		t.Fatal(err)
	}
	if fresh.KeyHash == issued.KeyHash {
		t.Fatal("expected rotated API client key hash")
	}
}

func TestSocialLoginCreatesUser(t *testing.T) {
	t.Setenv("AUTH_REGISTER", "true")
	client, _ := seeded(t, "admin@example.com")
	client.FakeSocial(social.Google, &social.Profile{
		Provider:      social.Google,
		ID:            "google-1",
		Name:          "Social User",
		Email:         "social@example.com",
		EmailVerified: true,
	}).Get("/auth/google/callback").AssertRedirect("/admin/dashboard")

	client.AssertDatabaseHas("users", db.Values{"email": "social@example.com"})
	user, err := model.Query[models.User]().Where("email", "=", "social@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if user.Provider == nil || *user.Provider != "google" || user.ProviderID == nil || *user.ProviderID != "google-1" {
		t.Fatalf("provider=%v id=%v", user.Provider, user.ProviderID)
	}
	if user.EmailVerifiedAt == nil {
		t.Fatal("the provider vouched for the address, so the account is verified")
	}
}

func TestSocialLoginWontCreateAccountsWhenRegistrationIsClosed(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	client.FakeSocial(social.Google, &social.Profile{
		Provider:      social.Google,
		ID:            "google-2",
		Email:         "stranger@example.com",
		EmailVerified: true,
	}).Get("/auth/google/callback").AssertRedirect("/login")

	client.AssertDatabaseMissing("users", db.Values{"email": "stranger@example.com"})
}

func TestRestoringADictionaryLeavesEarlierDeletedItemsInTheTrash(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	as.Post("/admin/dictionaries", url.Values{"code": {"priority"}, "name": {"Priority"}})
	dict, err := model.Query[dictionaries.Dictionary]().Where("code", "=", "priority").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	path := "/admin/dictionaries/" + strconv.FormatInt(dict.ID, 10)
	for _, value := range []string{"high", "low"} {
		as.Post(path+"/items", url.Values{"label": {value}, "value": {value}, "sort": {"1"}, "enabled": {"1"}}).
			AssertRedirect(path)
	}
	low, err := model.Query[dictionaries.DictionaryItem]().Where("value", "=", "low").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	as.Delete(path + "/items/" + strconv.FormatInt(low.ID, 10)).AssertRedirect(path)
	client.Travel(time.Second)
	as.Delete(path).AssertRedirect("/admin/dictionaries")
	as.Post(path+"/restore", nil).AssertRedirect("/admin/dictionaries?trash=1")

	items, err := dictionaries.ItemsByCode(client.Context(), "priority")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Value != "high" {
		t.Fatalf("want only high back, got %#v", items)
	}
}

func TestAllowlistRefusesBadEntriesAndSelfLockout(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin).WithIP("198.51.100.5")

	as.Post("/admin/login-security/allowlist", url.Values{"cidr": {"not-an-ip"}}).AssertInvalid("cidr")
	as.Post("/admin/login-security/allowlist", url.Values{"cidr": {"203.0.113.0/24"}}).AssertInvalid("cidr")
	client.AssertDatabaseCount("ip_allowlist_entries", 0)

	as.Post("/admin/login-security/allowlist", url.Values{"cidr": {"198.51.100.0/24"}}).AssertRedirect("/admin/login-security")
	as.Post("/admin/login-security/allowlist", url.Values{"cidr": {"203.0.113.0/24"}}).AssertRedirect("/admin/login-security")
	mine, err := model.Query[models.IPAllowlistEntry]().Where("cidr", "=", "198.51.100.0/24").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	as.Delete("/admin/login-security/allowlist/" + strconv.FormatInt(mine.ID, 10)).AssertInvalid("cidr")
	client.AssertDatabaseCount("ip_allowlist_entries", 2)
}

func TestImportedUsersAreHeldToTheUserFormRules(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	job := models.ImportJob{UserID: admin.ID, Kind: models.ImportKindUsers, Status: models.ImportQueued}
	if err := model.Create(ctx, &job); err != nil {
		t.Fatal(err)
	}
	name := "import-users-" + strconv.FormatInt(job.ID, 10) + ".csv"
	csv := "name,email,password\n" +
		"Mixed Case,Mixed@Example.com,Import123\n" +
		"Bad Email,not-an-email,Import123\n" +
		"Admin Again,ADMIN@example.com,Import123\n" +
		"Weak,weak@example.com,short\n"
	if err := storage.Use("local").Put(ctx, tenancy.FilePath(ctx, "imports/"+name), []byte(csv)); err != nil {
		t.Fatal(err)
	}
	if err := model.Update(ctx, &job, db.Values{"path": name}); err != nil {
		t.Fatal(err)
	}

	queuetest.Attempt(t, ctx, jobs.ImportUsers{ImportID: job.ID}).AssertSucceeded()

	client.AssertDatabaseHas("users", db.Values{"email": "mixed@example.com"})
	client.AssertDatabaseCount("users", 3)
	done, err := model.Query[models.ImportJob]().Find(ctx, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if done.Rows != 1 || done.Failed != 3 {
		t.Fatalf("rows=%d failed=%d, want 1 and 3", done.Rows, done.Failed)
	}
}

func TestSocialLoginMatchesAnExistingEmailWhateverItsCase(t *testing.T) {
	t.Setenv("AUTH_REGISTER", "true")
	client, _ := seeded(t, "admin@example.com")
	client.FakeSocial(social.Google, &social.Profile{
		Provider:      social.Google,
		ID:            "google-3",
		Email:         "Admin@Example.com",
		EmailVerified: true,
	}).Get("/auth/google/callback").AssertRedirect("/admin/dashboard")

	client.AssertDatabaseCount("users", 2)
	client.AssertDatabaseHas("users", db.Values{"email": "admin@example.com", "provider": "google"})
}

func TestSocialLoginDoesNotTakeOverUnverifiedAccounts(t *testing.T) {
	t.Setenv("AUTH_REGISTER", "true")
	client, _ := seeded(t, "admin@example.com")
	pending := models.User{Name: "Pending", Email: "pending@example.com", Password: "hashed"}
	if err := model.Create(client.Context(), &pending); err != nil {
		t.Fatal(err)
	}

	client.FakeSocial(social.Google, &social.Profile{
		Provider:      social.Google,
		ID:            "google-pending",
		Email:         "pending@example.com",
		EmailVerified: true,
	}).Get("/auth/google/callback").AssertRedirect("/login")

	saved, err := model.Query[models.User]().Find(client.Context(), pending.ID)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Provider != nil {
		t.Fatalf("provider linked unexpectedly: %v", saved.Provider)
	}
}

func TestPlanChangesMadeElsewhereReachEveryProcess(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	ctx := client.Context()
	tenant := &models.Tenant{Plan: "pro"}

	// Another server turns webhooks off for pro.
	row := models.PlanEntitlement{Plan: "pro", Feature: "webhooks", Enabled: false}
	if err := model.Create(ctx, &row); err != nil {
		t.Fatal(err)
	}
	features.Invalidate(ctx)
	if features.TenantHas(ctx, tenant, "webhooks") {
		t.Fatal("a fresh process used the built-in defaults instead of the saved matrix")
	}
	if !features.TenantHas(ctx, tenant, "articles") {
		t.Fatal("a feature without a saved row lost its module default")
	}

	if err := model.Update(ctx, &row, db.Values{"enabled": true}); err != nil {
		t.Fatal(err)
	}
	client.Travel(time.Minute)
	if !features.TenantHas(client.Context(), tenant, "webhooks") {
		t.Fatal("a change saved elsewhere never reached this process")
	}
}

func TestImportsAndExportsUseTheConfiguredSharedDisk(t *testing.T) {
	t.Setenv("FILES_DISK", "public")
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	exp := models.Export{UserID: admin.ID, Kind: models.ExportKindOperationLogs, Status: models.ExportQueued}
	if err := model.Create(ctx, &exp); err != nil {
		t.Fatal(err)
	}

	// Tests share the real storage directories, so start from neither disk holding the file.
	path := tenancy.FilePath(ctx, "exports/operation-logs-"+strconv.FormatInt(exp.ID, 10)+".csv")
	clear := func() {
		_ = storage.Use("local").Delete(ctx, path)
		_ = storage.Use("public").Delete(ctx, path)
	}
	clear()
	t.Cleanup(clear)

	queuetest.Attempt(t, ctx, jobs.ExportOperationLogs{ExportID: exp.ID, Filter: oplog.Filter{Tz: "UTC"}}).AssertSucceeded()

	if ok, _ := storage.Use("public").Exists(ctx, path); !ok {
		t.Fatal("export not written to FILES_DISK")
	}
	if ok, _ := storage.Use("local").Exists(ctx, path); ok {
		t.Fatal("export written to the machine-local disk")
	}
	client.ActingAs(&admin).Get("/admin/exports/" + strconv.FormatInt(exp.ID, 10) + "/download").AssertOK()
}
