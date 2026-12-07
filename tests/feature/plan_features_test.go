package feature_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"go.laravel.com/webtest"

	"app/actions"
	"app/actions/tenants"
	"app/internal/features"
	"app/internal/logretention"
	"app/internal/metering"
	"app/internal/quota"
	"app/internal/tenancy"
	"app/jobs"
	"app/models"
)

// acmeOwner signs in as acme's administrator.
func acmeOwner(t *testing.T, client *laraveltest.Client) *laraveltest.Client {
	t.Helper()
	acme := client.NewBrowser()
	acme.Post(acmeURL+"/login", url.Values{"email": {"owner@acme.test"}, "password": {"AcmeSecret1"}}).
		AssertRedirect(acmeURL + "/dashboard")
	return acme
}

func onPlan(t *testing.T, client *laraveltest.Client, tenant *models.Tenant, plan string) {
	t.Helper()
	if err := features.SetPlan(client.Context(), tenant, plan, nil, nil); err != nil {
		t.Fatal(err)
	}
}

func TestPlansCapHowManyUsersATenantHas(t *testing.T) {
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	provisionAcme(t, client)
	setLimit(t, client, "pro", quota.Users, 2)
	acme := acmeOwner(t, client)

	newUser := func(email string) url.Values {
		return url.Values{"name": {"Teammate"}, "email": {email}, "password": {"Teammate-Secret-42"}}
	}
	acme.Post(acmeURL+"/users", newUser("second@acme.test")).AssertRedirect("/users")
	acme.Post(acmeURL+"/users", newUser("third@acme.test")).AssertRedirect("/users")
	acme.Get(acmeURL + "/users/create").AssertRedirect("/users")

	acmeCtx, err := tenancy.Enter(client.Context(), findTenant(t, client, "acme"))
	if err != nil {
		t.Fatal(err)
	}
	if !userExists(t, acmeCtx, "second@acme.test") || userExists(t, acmeCtx, "third@acme.test") {
		t.Fatal("want the second user created and the third refused")
	}
	if _, err := actions.CreateUser(acmeCtx, actions.UserInput{Name: "Import", Email: "import@acme.test", Password: "x"}); err != actions.ErrUserLimit {
		t.Fatalf("got %v, want the user limit", err)
	}
}

func TestPlatformBackupsDoNotDependOnThePlanButDownloadsDo(t *testing.T) {
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t),
		laraveltest.Env(map[string]string{"TENANT_BACKUP_DAILY": "true"}))
	tenant := provisionAcme(t, client)
	onPlan(t, client, &tenant, "free")
	name, err := tenants.Backup(client.Context(), &tenant)
	if err != nil {
		t.Fatal(err)
	}
	acme := acmeOwner(t, client)
	acme.Get(acmeURL + "/backups").AssertForbidden()
	acme.Get(acmeURL + "/backups/" + name + "/download").AssertForbidden()

	onPlan(t, client, &tenant, "pro")
	acme.Get(acmeURL+"/backups").AssertOK().
		AssertInertia("admin/backups/Index").
		AssertProp("keep", 14).
		AssertInertiaMatches(func(props *webtest.JSON) { props.Count("backups", 1).Etc() })
	download := acme.Get(acmeURL + "/backups/" + name + "/download").AssertOK()
	if len(download.Body) == 0 {
		t.Fatal("the download is empty")
	}
	acme.Get(acmeURL + "/backups/20000101-000000.000.sqlite/download").AssertNotFound()

	acmeCtx, err := tenancy.Enter(client.Context(), findTenant(t, client, "acme"))
	if err != nil {
		t.Fatal(err)
	}
	if logged, err := model.Query[models.SecurityLog]().Where("event", "=", models.SecBackupDownloaded).Exists(acmeCtx); err != nil || !logged {
		t.Fatalf("the download wasn't logged (%v)", err)
	}
}

func TestWebhooksNeedTheirPlanFeature(t *testing.T) {
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	acmeCtx, err := tenancy.Enter(client.Context(), tenant)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := actions.CreateWebhook(acmeCtx, "https://example.com/hooks", "*"); err != nil {
		t.Fatal(err)
	}
	queued := queuetest.New(client)
	acme := acmeOwner(t, client)
	acme.Get(acmeURL + "/webhooks").AssertOK()

	onPlan(t, client, &tenant, "free")
	acme.Get(acmeURL + "/webhooks").AssertForbidden()
	if acmeCtx, err = tenancy.Enter(client.Context(), findTenant(t, client, "acme")); err != nil {
		t.Fatal(err)
	}
	if err := jobs.DispatchWebhooks(acmeCtx, "user.created", map[string]any{}); err != nil {
		t.Fatal(err)
	}
	queued.AssertNotPushed[jobs.DeliverWebhook]()
}

func TestUsageIsRecordedOnEveryPlan(t *testing.T) {
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	onPlan(t, client, &tenant, "free")

	api := apiTokenAt(t, client, acmeURL+"/api/v1/tokens", "owner@acme.test", "AcmeSecret1")
	api.GetJSON(acmeURL + "/api/v1/me").AssertOK()
	api.GetJSON(acmeURL + "/api/v1/usage").AssertOK()

	acmeCtx, err := tenancy.Enter(client.Context(), findTenant(t, client, "acme"))
	if err != nil {
		t.Fatal(err)
	}
	if got := metering.Count(acmeCtx, date.Now(acmeCtx).UTC().Format("2006-01-02"), "api"); got != 2 {
		t.Fatalf("counted %d API calls, want 2", got)
	}
}

func TestMediaProtectionNeedsItsPlanFeature(t *testing.T) {
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	onPlan(t, client, &tenant, "free")
	api := apiTokenAt(t, client, acmeURL+"/api/v1/tokens", "owner@acme.test", "AcmeSecret1")

	refused := api.Upload(acmeURL+"/api/v1/media", url.Values{"visibility": {"private"}},
		webtest.File{Field: "file", Name: "notes.txt", Content: []byte("secret")}).
		AssertStatus(http.StatusUnprocessableEntity)
	if !strings.Contains(refused.Body, "media protection") {
		t.Fatalf("want the plan message, got %s", refused.Body)
	}
	api.PutJSON(acmeURL+"/api/v1/settings/watermark", map[string]any{"position": "tiled", "opacity": 40}).
		AssertForbidden()

	onPlan(t, client, &tenant, "pro")
	api.Upload(acmeURL+"/api/v1/media", url.Values{"visibility": {"private"}},
		webtest.File{Field: "file", Name: "notes.txt", Content: []byte("secret")}).
		AssertCreated()
}

func TestSingleSignOnIsOfferedOnlyOnPlansThatIncludeIt(t *testing.T) {
	t.Setenv("GOOGLE_CLIENT_ID", "id")
	t.Setenv("GOOGLE_CLIENT_SECRET", "secret")
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)

	providers := func() []string {
		return client.NewBrowser().Get(acmeURL + "/login").AssertOK().Prop[[]string]("social_providers")
	}
	if got := providers(); len(got) != 0 {
		t.Fatalf("pro offers %v, want no providers", got)
	}
	client.NewBrowser().Get(acmeURL + "/auth/google/redirect").AssertNotFound()

	onPlan(t, client, &tenant, "enterprise")
	if got := providers(); len(got) != 1 || got[0] != "google" {
		t.Fatalf("enterprise offers %v, want google", got)
	}
}

func TestPlansCapLogRetention(t *testing.T) {
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	onPlan(t, client, &tenant, "free")
	acme := acmeOwner(t, client)

	policy := func(days string) url.Values {
		return url.Values{
			"min_password_length": {"10"}, "lockout_attempts": {"3"}, "lockout_minutes": {"2"}, "session_max_days": {"7"},
			"operation_days": {days}, "security_days": {days},
		}
	}
	acme.Put(acmeURL+"/login-security", policy("90")).AssertInvalid("operation_days", "security_days")
	acme.Put(acmeURL+"/login-security", policy("30")).AssertRedirect("/login-security")

	acmeCtx, err := tenancy.Enter(client.Context(), findTenant(t, client, "acme"))
	if err != nil {
		t.Fatal(err)
	}
	// The defaults (90 and 365 days) are cut to what the plan keeps.
	if got := logretention.Load(acmeCtx); got.OperationDays != 30 || got.SecurityDays != 30 {
		t.Fatalf("got %+v, want both capped at 30 days", got)
	}
}

func userExists(t *testing.T, ctx context.Context, email string) bool {
	t.Helper()
	exists, err := model.Query[models.User]().Where("email", "=", email).Exists(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return exists
}

func TestBackupsAreOffOnEveryPlanWithoutDailyBackups(t *testing.T) {
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	provisionAcme(t, client)

	acmeOwner(t, client).Get(acmeURL + "/backups").AssertForbidden()
	if features.TenantHas(client.Context(), &models.Tenant{Plan: "pro"}, features.Backups) {
		t.Fatal("pro has backups on a system that makes none")
	}
	for _, offer := range features.KnownFeatures(client.Context()) {
		if offer.Slug == features.Backups && offer.Available {
			t.Fatal("the entitlements page offers backups the system doesn't make")
		}
	}
}

func TestPublicRoutesStayOpenBehindTheIPAllowlist(t *testing.T) {
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	onPlan(t, client, &tenant, "enterprise")
	acmeCtx, err := tenancy.Enter(client.Context(), findTenant(t, client, "acme"))
	if err != nil {
		t.Fatal(err)
	}
	if err := model.Create(acmeCtx, &models.IPAllowlistEntry{CIDR: "203.0.113.7"}); err != nil {
		t.Fatal(err)
	}

	visitor := client.NewBrowser().WithIP("198.51.100.1")
	visitor.Get(acmeURL + "/login").AssertForbidden()
	visitor.GetJSON(acmeURL + "/api/v1/me").AssertForbidden()
	// A share link the visitor holds is public: no such link, but no 403 either.
	visitor.Get(acmeURL + "/shared/media/nope").AssertNotFound()
}
