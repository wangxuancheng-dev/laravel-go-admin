package feature_test

import (
	"net/url"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/actions"
	"app/actions/tenants"
	"app/internal/i18n"
	"app/internal/tenancy"
	"app/models"
	"app/tests"
)

func TestEachConsoleListsItsDashboardFirst(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	provisionAcme(t, client)
	owner := client.NewBrowser()
	owner.Post(acmeURL+"/login", url.Values{"email": {"owner@acme.test"}, "password": {"AcmeSecret1"}}).
		AssertRedirect(acmeURL + "/admin/dashboard")

	for home, as := range map[string]*laraveltest.Client{
		platformURL + "/platform/dashboard": client.ActingAs(&admin),
		acmeURL + "/admin/dashboard":        owner,
	} {
		as.Get(home).AssertInertiaMatches(func(props *webtest.JSON) {
			props.First("menus", func(menu *webtest.JSON) { menu.Equals("title", "Dashboard").Etc() })
		})
	}
}

func TestCreateAdminCommandMakesAPlatformOperator(t *testing.T) {
	t.Parallel()
	client := tests.New(t, tenancyOn)

	client.Command("admin:create --name Ops --email Ops@Example.com --password OpsSecret1").
		AssertSuccessful().
		AssertErrorOutputContains("platform console")
	client.Command("admin:create --name Ops --email ops@example.com --password OpsSecret1").AssertFailed()

	browser := client.NewBrowser()
	browser.Post(platformURL+"/login", url.Values{"email": {"ops@example.com"}, "password": {"OpsSecret1"}}).
		AssertRedirect(platformURL + "/platform/dashboard")
	browser.Get(platformURL + "/platform/users").AssertOK().AssertInertia("admin/users/Index")
}

func TestOperatorsAreManagedInThePlatformConsole(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn)

	client.ActingAs(&admin).Post(platformURL+"/platform/users", url.Values{
		"name":     {"Second operator"},
		"email":    {"second@example.com"},
		"password": {"Password123"},
	}).AssertRedirect("/platform/users")

	client.AssertDatabaseHas("users", db.Values{"email": "second@example.com"})
}

func TestPlatformTenantsIndexFilters(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn)
	ready := models.Tenant{Code: "readyco", Name: "Ready Co", Status: models.TenantReady, Plan: "pro", DatabaseURL: crypt.NewEncrypted("unused")}
	pending := models.Tenant{Code: "pendco", Name: "Pending Co", Status: models.TenantPending, Plan: "free", DatabaseURL: crypt.NewEncrypted("unused")}
	if err := model.Create(client.Context(), &ready); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(client.Context(), &pending); err != nil {
		t.Fatal(err)
	}

	as := client.ActingAs(&admin)
	as.Get(platformURL + "/platform/tenants?q=ready&status=ready&plan=pro").
		AssertOK().
		AssertInertia("platform/tenants/Index").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("q", "ready")
			props.Equals("status", "ready")
			props.Equals("plan", "pro")
			props.Count("tenants.data", 1).First("tenants.data", func(row *webtest.JSON) {
				row.Equals("code", "readyco").Etc()
			})
			props.Equals("tenants.total", 1)
		})
}

func TestPlatformTenantsIndexFiltersMigrationStatus(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn)
	version := tenants.SchemaVersion()
	current := models.Tenant{
		Code: "curco", Name: "Current Co", Status: models.TenantReady, Plan: "free",
		DatabaseURL: crypt.NewEncrypted("unused"), SchemaVersion: &version,
	}
	behind := models.Tenant{
		Code: "oldco", Name: "Old Co", Status: models.TenantReady, Plan: "free",
		DatabaseURL: crypt.NewEncrypted("unused"),
	}
	failed := models.Tenant{
		Code: "badco", Name: "Bad Co", Status: models.TenantReady, Plan: "free",
		DatabaseURL: crypt.NewEncrypted("unused"),
	}
	for _, tenant := range []*models.Tenant{&current, &behind, &failed} {
		if err := model.Create(client.Context(), tenant); err != nil {
			t.Fatal(err)
		}
	}
	op := models.TenantOperation{
		TenantID: failed.ID, TenantCode: failed.Code,
		Kind: models.OperationMigrate, Status: models.OperationFailed,
	}
	if err := model.Create(client.Context(), &op); err != nil {
		t.Fatal(err)
	}

	as := client.ActingAs(&admin)
	as.Get(platformURL + "/platform/tenants?migration=current").
		AssertOK().
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("migration", "current")
			props.Count("tenants.data", 1).First("tenants.data", func(row *webtest.JSON) {
				row.Equals("code", "curco").Equals("migration_status", tenants.MigrationCurrent).Etc()
			})
		})
	as.Get(platformURL + "/platform/tenants?migration=pending").
		AssertOK().
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("tenants.data", 1).First("tenants.data", func(row *webtest.JSON) {
				row.Equals("code", "oldco").Equals("migration_status", tenants.MigrationPending).Etc()
			})
		})
	as.Get(platformURL + "/platform/tenants?migration=failed").
		AssertOK().
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("tenants.data", 1).First("tenants.data", func(row *webtest.JSON) {
				row.Equals("code", "badco").Equals("migration_status", tenants.MigrationFailed).Etc()
			})
		})
}

func TestPlatformTenantInvitesListAndRevoke(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	path := platformURL + "/platform/tenants/" + strconv.FormatInt(tenant.ID, 10)
	as := client.ActingAs(&admin)

	shown := as.Post(path+"/invites", url.Values{}).AssertRedirect(path).AssertFlash("status", "Invite link created.")
	client.AssertDatabaseCount("tenant_invites", 1)
	if link := shown.Flash[string]("invite_link"); !strings.Contains(link, "/register?invite=") {
		t.Fatalf("invite link %q should point at registration", link)
	}

	as.Get(path).AssertOK().AssertFlashMissing("invite_link").AssertInertia("platform/tenants/Show").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Has("invites")
		})

	invite, err := model.Query[models.TenantInvite]().First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	as.Delete(path + "/invites/" + strconv.FormatInt(invite.ID, 10)).AssertRedirect(path)
	client.AssertDatabaseMissing("tenant_invites", db.Values{"id": invite.ID})
}

func TestPlatformTenantProfileUpdate(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	path := platformURL + "/platform/tenants/" + strconv.FormatInt(tenant.ID, 10)

	client.ActingAs(&admin).Put(path, url.Values{
		"name":      {"Acme Renamed"},
		"domains[]": {"acme.example.org"},
	}).AssertRedirect(path)
	client.AssertDatabaseHas("tenants", db.Values{"id": tenant.ID, "name": "Acme Renamed"})
	client.AssertDatabaseHas("tenant_domains", db.Values{"tenant_id": tenant.ID, "host": "acme.example.org"})
}

func TestPlatformDashboardListsOps(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn)
	tenant := models.Tenant{Code: "opsco", Name: "Ops Co", Status: models.TenantReady, DatabaseURL: crypt.NewEncrypted("unused")}
	if err := model.Create(client.Context(), &tenant); err != nil {
		t.Fatal(err)
	}
	msg := i18n.Literal("disk full")
	failed := models.TenantOperation{
		TenantID: tenant.ID, TenantCode: tenant.Code, Kind: models.OperationBackup,
		Status: models.OperationFailed, Message: &msg,
	}
	active := models.TenantOperation{
		TenantID: tenant.ID, TenantCode: tenant.Code, Kind: models.OperationMigrate,
		Status: models.OperationQueued,
	}
	if err := model.Create(client.Context(), &failed); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(client.Context(), &active); err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&admin).Get(platformURL + "/platform/dashboard").
		AssertOK().
		AssertInertia("platform/Dashboard").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Has("active_ops")
			props.Has("failed_ops")
		})
}

func TestPlatformDashboardCountsNeedsMigration(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn)
	version := tenants.SchemaVersion()
	current := models.Tenant{
		Code: "curco", Name: "Current Co", Status: models.TenantReady,
		DatabaseURL: crypt.NewEncrypted("unused"), SchemaVersion: &version,
	}
	behind := models.Tenant{
		Code: "oldco", Name: "Old Co", Status: models.TenantReady,
		DatabaseURL: crypt.NewEncrypted("unused"),
	}
	for _, tenant := range []*models.Tenant{&current, &behind} {
		if err := model.Create(client.Context(), tenant); err != nil {
			t.Fatal(err)
		}
	}

	client.ActingAs(&admin).Get(platformURL+"/platform/dashboard").
		AssertOK().
		AssertProp("stats.needs_migration", 1)
}

func TestPlatformViewerCanOnlyLook(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	viewer, err := model.Query[models.Role]().Where("slug", "=", "viewer").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	user, err := actions.CreateUser(client.Context(), actions.UserInput{
		Name: "Viewer", Email: "viewer@example.com", Password: "Password123", RoleIDs: []int64{viewer.ID},
	})
	if err != nil {
		t.Fatal(err)
	}

	as := client.ActingAs(&user)
	tenantPath := platformURL + "/platform/tenants/" + strconv.FormatInt(tenant.ID, 10)
	as.Get(platformURL + "/platform/tenants").AssertOK()
	as.Get(tenantPath).AssertOK().
		AssertPropMissing("tenant_users").
		ReloadOnly("tenant_users").
		AssertProp("tenant_users", []string{})
	as.Post(tenantPath+"/operations", url.Values{"kind": {models.OperationBackup}}).AssertForbidden()
	as.Post(tenantPath+"/suspension", nil).AssertForbidden()
	as.Get(platformURL + "/platform/users").AssertForbidden()
}

func TestInviteRegistersOneAccountOnTheTenantHost(t *testing.T) {
	t.Setenv("AUTH_REGISTER", "true")
	t.Setenv("AUTH_REGISTER_REQUIRE_INVITE", "true")
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)

	code := client.ActingAs(&admin).
		PostJSON(platformURL+"/platform/tenants/"+strconv.FormatInt(tenant.ID, 10)+"/invites", map[string]any{}).
		AssertCreated().JSON[struct {
		Invite string `json:"invite"`
	}]().Invite
	signUp := func(email string) map[string]string {
		return map[string]string{
			"name": "New", "email": email, "password": "NewUser123", "password_confirmation": "NewUser123", "invite": code,
		}
	}

	client.NewBrowser().PostJSON(acmeURL+"/register", signUp("first@acme.test")).AssertRedirect(acmeURL + "/email/verify")
	client.NewBrowser().PostJSON(acmeURL+"/register", signUp("second@acme.test")).AssertInvalid("invite")

	acme, err := tenancy.Enter(client.Context(), findTenant(t, client, "acme"))
	if err != nil {
		t.Fatal(err)
	}
	notes, err := model.Query[models.Notification]().Where("type", "=", models.NotifyUserCreated).Get(acme)
	if err != nil {
		t.Fatal(err)
	}
	if want := "New (first@acme.test) signed up."; len(notes) != 1 || notes[0].Body.String() != want {
		t.Fatalf("user managers got %+v, want one saying %q", notes, want)
	}
}

func TestFailedJobsStayInTheirConsole(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	failJob(t, client, "platform-job", `{}`)
	failJob(t, client, "acme-job", `{"tenancy.tenant_id":`+strconv.FormatInt(tenant.ID, 10)+`}`)
	failJob(t, client, "other-job", `{"tenancy.tenant_id":999}`)

	client.ActingAs(&admin).Get(platformURL + "/platform/failed-jobs").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("jobs", 1).First("jobs", func(job *webtest.JSON) { job.Equals("id", "platform-job").Etc() }).Etc()
		})

	acme := client.NewBrowser()
	acme.Post(acmeURL+"/login", url.Values{"email": {"owner@acme.test"}, "password": {"AcmeSecret1"}}).
		AssertRedirect(acmeURL + "/admin/dashboard")
	acme.Get(acmeURL + "/admin/failed-jobs").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("jobs", 1).First("jobs", func(job *webtest.JSON) { job.Equals("id", "acme-job").Etc() }).Etc()
		})
	acme.Delete(acmeURL + "/admin/failed-jobs/other-job").AssertNotFound()
	acme.Post(acmeURL+"/admin/failed-jobs/other-job/retry", nil).AssertNotFound()
}

func TestFailedJobMutationsNeedManagePermission(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	viewer := userWith(t, client, "logs-viewer@example.com", "logs.view")
	failJob(t, client, "viewer-job", `{}`)
	client.ActingAs(&viewer).Get("/admin/failed-jobs").AssertOK()
	client.ActingAs(&viewer).Post("/admin/failed-jobs/viewer-job/retry", nil).AssertForbidden()
	client.ActingAs(&viewer).Delete("/admin/failed-jobs/viewer-job").AssertForbidden()
}

func TestFailedJobsIndexFilters(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	failJob(t, client, "mail-job", `{}`)
	if err := db.Table("failed_jobs").Insert(client.Context(), db.Values{
		"job_id": "export-job", "connection": "sync", "queue": "exports",
		"payload": `{"id":"export-job","job":"app/jobs.ExportOperationLogs","data":{}}`,
		"error":   "disk full", "failed_at": date.Now(client.Context()).UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	as := client.ActingAs(&admin)

	as.Get("/admin/failed-jobs?q=disk").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("q", "disk").Count("jobs", 1).
			First("jobs", func(job *webtest.JSON) { job.Equals("id", "export-job").Etc() }).Etc()
	})
	as.Get("/admin/failed-jobs?queue=exports").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("queue", "exports").Count("jobs", 1).
			First("jobs", func(job *webtest.JSON) { job.Equals("id", "export-job").Etc() }).Etc()
	})
	as.Get("/admin/failed-jobs?connection=sync").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("connection", "sync").Count("jobs", 1).
			First("jobs", func(job *webtest.JSON) { job.Equals("id", "export-job").Etc() }).Etc()
	})
	as.Get("/admin/failed-jobs?q=nobody-matches-this").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("jobs", 0).Etc()
	})
}

func failJob(t *testing.T, client *laraveltest.Client, id, hidden string) {
	t.Helper()
	payload := `{"id":"` + id + `","job":"unknown","data":{}`
	if hidden != "{}" {
		payload += `,"hidden_context":` + hidden
	}
	payload += `}`
	if err := db.Table("failed_jobs").Insert(client.Context(), db.Values{
		"job_id": id, "connection": "database", "queue": "default",
		"payload": payload, "error": "boom", "failed_at": date.Now(client.Context()).UTC(),
	}); err != nil {
		t.Fatal(err)
	}
}

func TestCustomDomainsCannotShadowPlatformHosts(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	path := platformURL + "/platform/tenants/" + strconv.FormatInt(tenant.ID, 10)

	for _, host := range []string{"globex.tenants.test", "platform.test"} {
		client.ActingAs(&admin).PutJSON(path, map[string]any{"name": "Acme", "domains": []string{host}}).
			AssertInvalid("domains.0")
	}
	client.ActingAs(&admin).PutJSON(path, map[string]any{"name": "Acme", "domains": []string{"acme.example.com"}}).
		AssertRedirect(path)
	// Saving again keeps its own domain.
	client.ActingAs(&admin).PutJSON(path, map[string]any{"name": "Acme", "domains": []string{"acme.example.com"}}).
		AssertRedirect(path)
}

func TestCustomDomainsCannotTakeAnotherTenantsDomain(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	other := models.Tenant{Code: "globex", Name: "Globex", Status: models.TenantReady, Plan: "free", DatabaseURL: crypt.NewEncrypted("unused")}
	if err := model.Create(client.Context(), &other); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(client.Context(), &models.TenantDomain{TenantID: other.ID, Host: "globex.example.com", IsPrimary: true, Status: models.DomainVerified}); err != nil {
		t.Fatal(err)
	}
	path := platformURL + "/platform/tenants/" + strconv.FormatInt(tenant.ID, 10)

	client.ActingAs(&admin).PutJSON(path, map[string]any{"name": "Acme", "domains": []string{"globex.example.com"}}).
		AssertInvalid("domains.0")
}

func TestPlatformAPIServesAccountRoutesButNotWebhooks(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	provisionAcme(t, client)

	platform := apiTokenAt(t, client, platformURL+"/api/v1/tokens", "admin@example.com", "Admin123")
	platform.GetJSON(platformURL + "/api/v1/me").AssertOK()
	platform.GetJSON(platformURL + "/api/v1/users").AssertOK()
	platform.GetJSON(platformURL + "/api/v1/webhooks").AssertNotFound()

	tenant := apiTokenAt(t, client, acmeURL+"/api/v1/tokens", "owner@acme.test", "AcmeSecret1")
	tenant.GetJSON(acmeURL + "/api/v1/webhooks").AssertOK()
}
