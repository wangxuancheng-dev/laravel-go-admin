package feature_test

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/actions/tenants"
	"app/internal/tenancy"
	"app/models"
	"app/modules/appbuilds"
	"app/modules/settings"
)

const (
	buildsAPI   = platformURL + "/api/v1/app-builds"
	keyPassword = "0123456789abcdef0123"
	androidFile = "PK\x03\x04 an app"
)

var keyBase64 = base64.StdEncoding.EncodeToString([]byte("a keystore"))

func init() {
	moduleContracts = append(moduleContracts, func(c *contract, _ *laraveltest.Client) {
		b := startAppBuilds(c.t)
		b.queue("china").AssertRedirect(b.page)
		work := c.call("POST /app-builds/claim", nil, nil, func() *webtest.Response { return b.agent.PostJSON(buildsAPI+"/claim", nil) }).
			JSON[appbuilds.Work]()
		at := buildsAPI + "/" + strconv.FormatInt(work.ID, 10)
		c.required("POST /app-builds/{build}/signing-key", b.agent.PostJSON(at+"/signing-key", map[string]any{}))
		c.call("POST /app-builds/{build}/signing-key", nil, appbuilds.SigningKeyForm{}, func() *webtest.Response {
			return b.agent.PostJSON(at+"/signing-key", map[string]any{"keystore_secret": keyBase64, "password": keyPassword})
		})
		c.required("POST /app-builds/{build}/package", b.agent.PostJSON(at+"/package", map[string]any{}))
		c.call("POST /app-builds/{build}/package", nil, appbuilds.PackageForm{}, func() *webtest.Response {
			return b.send(at, androidFile)
		})
		b.queue("google")
		work = c.call("POST /app-builds/claim", nil, nil, func() *webtest.Response { return b.agent.PostJSON(buildsAPI+"/claim", nil) }).
			JSON[appbuilds.Work]()
		at = buildsAPI + "/" + strconv.FormatInt(work.ID, 10)
		c.required("POST /app-builds/{build}/failure", b.agent.PostJSON(at+"/failure", map[string]any{}))
		c.call("POST /app-builds/{build}/failure", nil, appbuilds.FailureForm{}, func() *webtest.Response {
			return b.agent.PostJSON(at+"/failure", map[string]any{"error": "no luck"})
		})
	})
}

// appBuilds is a platform with one tenant ready to have its app built.
type appBuilds struct {
	t               *testing.T
	client          *laraveltest.Client
	operator, agent *laraveltest.Client
	page            string
}

func startAppBuilds(t *testing.T) appBuilds {
	t.Helper()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t),
		laraveltest.Env(map[string]string{"APP_URL": "https://platform.test"}))
	tenant := provisionAcme(t, client)
	b := appBuilds{
		t: t, client: client, operator: client.NewBrowser().ActingAs(&admin),
		page: platformURL + "/platform/tenants/" + strconv.FormatInt(tenant.ID, 10) + "/app",
	}
	b.save(nil).AssertRedirect(b.page)
	// Refused until the tenant's own settings are ready.
	b.queue("china").AssertInvalid("target")
	inTenant, err := tenancy.Enter(client.Context(), findTenant(t, client, "acme"))
	if err != nil {
		t.Fatal(err)
	}
	if err := settings.PutMany(inTenant, map[string]string{
		settings.KeyPrivacyURL: "https://acme.test/privacy", settings.KeyLogoMediaID: "1",
	}); err != nil {
		t.Fatal(err)
	}
	b.agent = apiTokenAt(t, client, platformURL+"/api/v1/tokens", "admin@example.com", "Admin123")
	return b
}

func (b appBuilds) save(change url.Values) *webtest.Response {
	form := url.Values{
		"name": {"Acme"}, "app_id": {"com.acme.shop"}, "version": {"1.0.0"}, "jpush_app_key": {strings.Repeat("a", 24)},
		"google_services": {`{"client":[{"client_info":{"android_client_info":{"package_name":"com.acme.shop"}}}]}`},
	}
	for name, value := range change {
		form[name] = value
	}
	return b.operator.Put(b.page, form)
}

func (b appBuilds) queue(target string) *webtest.Response {
	return b.operator.Post(b.page+"/builds", url.Values{"target": {target}})
}

func (b appBuilds) claim() appbuilds.Work {
	b.t.Helper()
	return b.agent.PostJSON(buildsAPI+"/claim", nil).AssertOK().JSON[appbuilds.Work]()
}

func (b appBuilds) send(at, content string) *webtest.Response {
	return b.agent.WithHeader("Accept", "application/json").
		Upload(at+"/package", nil, webtest.File{Field: "package", Name: "app.apk", Content: []byte(content)})
}

func TestAnAppIsBuiltSignedWithOneKeyForeverAndDownloaded(t *testing.T) {
	t.Parallel()
	b := startAppBuilds(t)
	b.queue("china").AssertRedirect(b.page)
	b.queue("china").AssertInvalid("target")

	work := b.claim()
	var app map[string]any
	if err := json.Unmarshal(work.App, &app); err != nil {
		t.Fatal(err)
	}
	if work.Target != "china" || work.SigningKey != nil || app["siteUrl"] != "https://acme.tenants.test" ||
		app["appId"] != "com.acme.shop" || app["build"] != 1.0 || app["privacyUrl"] != "https://acme.test/privacy" {
		t.Fatalf("work = %+v, app = %v", work, app)
	}
	b.agent.PostJSON(buildsAPI+"/claim", nil).AssertNoContent()

	at := buildsAPI + "/" + strconv.FormatInt(work.ID, 10)
	key := map[string]any{"keystore_secret": keyBase64, "password": keyPassword}
	b.agent.PostJSON(at+"/signing-key", key).AssertNoContent()
	b.agent.PostJSON(at+"/signing-key", map[string]any{"keystore_secret": "b3RoZXI=", "password": keyPassword}).AssertStatus(409)
	b.send(at, "<html>").AssertInvalid("package")
	b.send(at, androidFile).AssertNoContent()
	b.send(at, androidFile).AssertNotFound()
	if got := b.operator.Get(platformURL + "/platform/app-builds/" + strconv.FormatInt(work.ID, 10) + "/package").AssertOK(); got.Body != androidFile {
		t.Fatalf("downloaded %q", got.Body)
	}

	b.queue("google").AssertRedirect(b.page)
	next := b.claim()
	if next.SigningKey == nil || next.SigningKey.Keystore != keyBase64 || next.SigningKey.Password != keyPassword {
		t.Fatalf("the second build got key %+v", next.SigningKey)
	}

	b.operator.Get(b.page + "/signing-key").AssertOK().AssertSee("release.jks")
	if logged, err := model.Query[models.SecurityLog]().Where("event", "=", models.SecSigningKeyDownloaded).Exists(b.client.Context()); err != nil || !logged {
		t.Fatalf("the key's download is not in the security log (err %v)", err)
	}
	logs, err := model.Query[models.OperationLog]().Get(b.client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if raw, _ := json.Marshal(logs); strings.Contains(string(raw), keyBase64) || strings.Contains(string(raw), keyPassword) {
		t.Fatal("the signing key is in the operation log")
	}
	stored, err := model.Query[appbuilds.App]().First(b.client.Context())
	if err != nil || stored.Keystore.Value != keyBase64 {
		t.Fatalf("stored key %v (err %v)", stored.Keystore, err)
	}
}

func TestABuildWhoseComputerDisappearsFailsAndCanBeRetried(t *testing.T) {
	t.Parallel()
	b := startAppBuilds(t)
	b.queue("china")
	work := b.claim()
	b.client.Travel(61 * time.Minute)
	b.agent.PostJSON(buildsAPI+"/claim", nil).AssertNoContent()
	b.agent.PostJSON(buildsAPI+"/"+strconv.FormatInt(work.ID, 10)+"/failure", map[string]any{"error": "late"}).AssertNotFound()
	b.queue("china").AssertRedirect(b.page)
	if again := b.claim(); again.ID == work.ID {
		t.Fatal("the lost build ran again under its old number")
	}
}

func TestWithoutTenancyTheSiteBuildsItsOwnApp(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", laraveltest.Env(map[string]string{"APP_URL": "https://example.com"}))
	const api = "https://example.com/api/v1/app-builds"
	b := appBuilds{t: t, client: client, operator: client.NewBrowser().ActingAs(&admin), page: "https://example.com/admin/app"}
	b.agent = apiTokenAt(t, client, "https://example.com/api/v1/tokens", "admin@example.com", "Admin123")
	b.operator.Get(b.page).AssertOK().AssertSee(`"tenant":null`)
	b.save(nil).AssertRedirect("/admin/app")
	b.save(url.Values{"version": {"1.0.1"}}).AssertRedirect("/admin/app")
	b.queue("china").AssertInvalid("target")
	if err := settings.PutMany(client.Context(), map[string]string{
		settings.KeyPrivacyURL: "https://example.com/privacy", settings.KeyLogoMediaID: "1",
	}); err != nil {
		t.Fatal(err)
	}
	b.queue("china").AssertRedirect("/admin/app")
	work := b.agent.PostJSON(api+"/claim", nil).AssertOK().JSON[appbuilds.Work]()
	if app := string(work.App); !strings.Contains(app, `"siteUrl":"https://example.com"`) || !strings.Contains(app, `"version":"1.0.1"`) {
		t.Fatalf("app = %s", app)
	}
	at := api + "/" + strconv.FormatInt(work.ID, 10)
	b.agent.PostJSON(at+"/signing-key", map[string]any{"keystore_secret": keyBase64, "password": keyPassword}).AssertNoContent()
	b.send(at, androidFile).AssertNoContent()
	if got := b.operator.Get("https://example.com/admin/app-builds/" + strconv.FormatInt(work.ID, 10) + "/package").AssertOK(); got.Body != androidFile {
		t.Fatalf("downloaded %q", got.Body)
	}
	b.operator.Get(b.page + "/signing-key").AssertOK().AssertSee("release.jks")
	editor := userWith(t, client, "editor@example.com", "settings.manage")
	client.NewBrowser().ActingAs(&editor).Get(b.page).AssertForbidden()
}

func TestATenantCantBuildApps(t *testing.T) {
	t.Parallel()
	b := startAppBuilds(t)
	inTenant, err := tenancy.Enter(b.client.Context(), findTenant(t, b.client, "acme"))
	if err != nil {
		t.Fatal(err)
	}
	owner, err := model.Query[models.User]().Where("email", "=", "owner@acme.test").First(inTenant)
	if err != nil {
		t.Fatal(err)
	}
	b.client.NewBrowser().ActingAs(&owner).Get(acmeURL + "/admin/app").AssertNotFound()
	apiTokenAt(t, b.client, acmeURL+"/api/v1/tokens", "owner@acme.test", "AcmeSecret1").
		PostJSON(acmeURL+"/api/v1/app-builds/claim", nil).AssertNotFound()
	if exists, err := model.Query[models.Permission]().Where("slug", "=", "platform.app_builds.manage").Exists(inTenant); err != nil || exists {
		t.Fatalf("the tenant's roles offer app builds (err %v)", err)
	}
}

func TestAnAppsBuildsRunOneAfterAnother(t *testing.T) {
	t.Parallel()
	b := startAppBuilds(t)
	b.queue("china").AssertRedirect(b.page)
	b.queue("google").AssertRedirect(b.page)
	first := b.claim()
	b.agent.PostJSON(buildsAPI+"/claim", nil).AssertNoContent()
	b.agent.PostJSON(buildsAPI+"/"+strconv.FormatInt(first.ID, 10)+"/failure", map[string]any{"error": "no luck"}).AssertNoContent()
	if next := b.claim(); next.Target != "google" {
		t.Fatalf("claimed %+v after the first build ended", next)
	}
}

func TestDeletingATenantDeletesItsPackages(t *testing.T) {
	t.Parallel()
	b := startAppBuilds(t)
	b.queue("china")
	b.send(buildsAPI+"/"+strconv.FormatInt(b.claim().ID, 10), androidFile).AssertNoContent()
	ctx := b.client.Context()
	build, err := model.Query[appbuilds.Build]().First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	disk := tenancy.SharedPrivateDisk()
	if stored, err := disk.Exists(ctx, *build.Path); err != nil || !stored {
		t.Fatalf("the package is not stored (err %v)", err)
	}
	tenant := findTenant(t, b.client, "acme")
	if _, err := tenants.Delete(ctx, &tenant); err != nil {
		t.Fatal(err)
	}
	if stored, err := disk.Exists(ctx, *build.Path); err != nil || stored {
		t.Fatalf("the package outlived its tenant (err %v)", err)
	}
}

func TestAppDetailsAreCheckedBeforeABuild(t *testing.T) {
	t.Parallel()
	b := startAppBuilds(t)
	for field, bad := range map[string]string{
		"name": "a//b", "app_id": "com.my-shop.app", "version": "1.0", "jpush_app_key": "secret", "google_services": `{"client":[]}`,
	} {
		b.save(url.Values{field: {bad}}).AssertInvalid(field)
	}
	b.save(url.Values{"app_id": {"com.other.shop"}}).AssertInvalid("google_services")
}

func TestOnlyOperatorsWithThePermissionReachAppBuilds(t *testing.T) {
	t.Parallel()
	b := startAppBuilds(t)
	viewer := userWith(t, b.client, "viewer@example.com", "platform.tenants.view", "platform.tenants.manage", "api.manage")
	browser := b.client.NewBrowser().ActingAs(&viewer)
	browser.Get(b.page).AssertForbidden()
	browser.Get(b.page + "/signing-key").AssertForbidden()
	apiTokenAt(t, b.client, platformURL+"/api/v1/tokens", "viewer@example.com", "Password123").
		PostJSON(buildsAPI+"/claim", nil).AssertForbidden()
	b.client.NewBrowser().PostJSON(buildsAPI+"/claim", nil).AssertUnauthorized()
}
