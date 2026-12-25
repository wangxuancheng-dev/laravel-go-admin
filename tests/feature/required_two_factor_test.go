package feature_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/internal/totp"
	"app/models"
)

var twoFactorRequired = laraveltest.Env(map[string]string{"AUTH_REQUIRE_TWO_FACTOR": "true"})

var inertiaPage = regexp.MustCompile(`(?is)<script\s(?:[^>]*\s)?data-page(?:[\s=][^>]*)?>(.*?)</script>`)

// twoFactorSetup reads the secret and recovery codes the setup page shows.
func twoFactorSetup(t *testing.T, res *webtest.Response) (secret string, recovery []string) {
	t.Helper()
	match := inertiaPage.FindStringSubmatch(res.Body)
	if match == nil {
		t.Fatal("the setup response isn't an Inertia page")
	}
	var page struct {
		Props struct {
			Secret   string   `json:"secret"`
			Recovery []string `json:"recovery"`
		} `json:"props"`
	}
	if err := json.Unmarshal([]byte(match[1]), &page); err != nil {
		t.Fatal(err)
	}
	return page.Props.Secret, page.Props.Recovery
}

func totpNow(t *testing.T, client *laraveltest.Client, secret string) string {
	t.Helper()
	code, err := totp.Code(secret, date.Now(client.Context()).UTC())
	if err != nil {
		t.Fatal(err)
	}
	return code
}

func TestRequiredTwoFactorHoldsAUserOnSetupUntilTheyConfirm(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", twoFactorRequired)
	client.Post("/login", url.Values{"email": {"admin@example.com"}, "password": {"Admin123"}}).
		AssertRedirect("/admin/dashboard")

	client.Get("/admin/dashboard").AssertRedirect("/admin/profile/two-factor")
	client.Get("/admin/users").AssertRedirect("/admin/profile/two-factor")
	client.GetJSON("/admin/users").AssertForbidden()
	setup := client.Get("/admin/profile/two-factor").AssertOK().AssertInertia("admin/profile/TwoFactorSetup").
		AssertInertiaMatches(func(props *webtest.JSON) { props.Equals("required", true).Etc() })
	secret, _ := twoFactorSetup(t, setup)

	client.Post("/admin/profile/two-factor", url.Values{
		"code": {totpNow(t, client, secret)}, "recovery_ack": {"1"},
	}).AssertRedirect("/admin/dashboard")
	client.Get("/admin/dashboard").AssertOK()
	client.Post("/logout", nil).AssertRedirect("/login")
}

func TestRequiredTwoFactorSendsAnInertiaDeleteToSetupWithAGet(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", twoFactorRequired)

	client.ActingAs(&admin).WithHeader("X-Inertia", "true").WithoutRedirects().Delete("/admin/users/1").
		AssertStatus(http.StatusSeeOther).AssertHeader("Location", "/admin/profile/two-factor")
	client.AssertDatabaseHas("users", map[string]any{"id": admin.ID, "deleted_at": nil})
}

func TestTheSetupSecretSurvivesReloadsAndTheNotificationStream(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", twoFactorRequired)
	as := client.ActingAs(&admin)

	secret, recovery := twoFactorSetup(t, as.Get("/admin/profile/two-factor").AssertOK())
	as.WithHeader("Accept", "text/event-stream").Get("/admin/notifications/stream").AssertForbidden()
	again, againRecovery := twoFactorSetup(t, as.Get("/admin/profile/two-factor").AssertOK())
	if again != secret || strings.Join(againRecovery, ",") != strings.Join(recovery, ",") {
		t.Fatal("reopening setup replaced the secret or recovery codes the user was shown")
	}
	as.AssertDatabaseHas("users", map[string]any{"id": admin.ID, "two_factor_secret": nil})

	as.Post("/admin/profile/two-factor", url.Values{
		"code": {totpNow(t, client, secret)}, "recovery_ack": {"1"},
	}).AssertRedirect("/admin/dashboard")
	as.Get("/admin/dashboard").AssertOK()
}

func TestAnOlderSetupCannotReplaceTwoFactorTurnedOnElsewhere(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	login := url.Values{"email": {"admin@example.com"}, "password": {"Admin123"}}
	stale := client.NewBrowser()
	stale.Post("/login", login).AssertRedirect("/admin/dashboard")
	staleSecret, _ := twoFactorSetup(t, stale.Get("/admin/profile/two-factor").AssertOK())

	fresh := client.NewBrowser()
	fresh.Post("/login", login).AssertRedirect("/admin/dashboard")
	freshSecret, _ := twoFactorSetup(t, fresh.Get("/admin/profile/two-factor").AssertOK())
	fresh.Post("/admin/profile/two-factor", url.Values{
		"code": {totpNow(t, client, freshSecret)}, "recovery_ack": {"1"},
	}).AssertRedirect("/admin/profile")

	stale.Post("/admin/profile/two-factor", url.Values{
		"code": {totpNow(t, client, staleSecret)}, "recovery_ack": {"1"},
	}).AssertRedirect("/login")
	kept, err := model.Query[models.User]().Find(client.Context(), admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	if kept.TwoFactorSecret.Value != freshSecret {
		t.Fatal("a setup started before two-factor was on replaced the secret in use")
	}
}

func TestConfirmingWithoutASetupSendsTheUserToStartOne(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")

	client.ActingAs(&admin).Post("/admin/profile/two-factor", url.Values{
		"code": {"123456"}, "recovery_ack": {"1"},
	}).
		AssertRedirect("/admin/profile/two-factor")
}

func TestRequiredTwoFactorSendsEachConsoleToItsOwnSetupPage(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t), twoFactorRequired)
	provisionAcme(t, client)
	client.Command("admin:create --name Ops --email ops@example.com --password OpsSecret1").AssertSuccessful()

	ops := client.NewBrowser()
	ops.Post(platformURL+"/login", url.Values{"email": {"ops@example.com"}, "password": {"OpsSecret1"}})
	ops.Get(platformURL + "/platform/dashboard").AssertRedirect("/platform/profile/two-factor")
	ops.Get(platformURL + "/platform/profile/two-factor").AssertOK().AssertInertia("admin/profile/TwoFactorSetup")

	owner := client.NewBrowser()
	owner.Post(acmeURL+"/login", url.Values{"email": {"owner@acme.test"}, "password": {"AcmeSecret1"}})
	owner.Get(acmeURL + "/admin/dashboard").AssertRedirect("/admin/profile/two-factor")
	secret, _ := twoFactorSetup(t, owner.Get(acmeURL+"/admin/profile/two-factor").AssertOK())
	owner.Post(acmeURL+"/admin/profile/two-factor", url.Values{
		"code": {totpNow(t, client, secret)}, "recovery_ack": {"1"},
	}).
		AssertRedirect(acmeURL + "/admin/dashboard")
	owner.Get(acmeURL + "/admin/dashboard").AssertOK()
}

func TestRequiredTwoFactorCannotBeTurnedOff(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", twoFactorRequired)
	secret := enableTwoFactor(t, client, &admin)
	code, err := totp.Code(secret, date.Now(client.Context()).UTC())
	if err != nil {
		t.Fatal(err)
	}
	as := client.ActingAs(&admin)

	as.Get("/admin/profile").AssertOK().
		AssertInertiaMatches(func(props *webtest.JSON) { props.Equals("two_factor_required", true).Etc() })
	as.DeleteJSON("/admin/profile/two-factor", map[string]string{"code": code}).
		AssertInvalidMessage("code", "Two-factor authentication is required for every account.")

	still, err := model.Query[models.User]().Find(client.Context(), admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !still.HasTwoFactor() {
		t.Fatal("two-factor was turned off although it is required")
	}
}

func TestRequiredTwoFactorRefusesAPITokensToAccountsWithoutIt(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", twoFactorRequired)

	client.PostJSON("/api/v1/tokens", map[string]string{"email": "admin@example.com", "password": "Admin123"}).
		AssertInvalid("otp")
}

func TestRequiredTwoFactorLetsAnImpersonatingOperatorThrough(t *testing.T) {
	t.Parallel()
	client, demo := seeded(t, "demo@example.com", twoFactorRequired)

	client.WithSession(map[string]any{"impersonating": map[string]any{"operator": "ops@example.com"}}).
		ActingAs(&demo).Get("/admin/dashboard").AssertOK()
}

func TestTwoFactorStaysOptionalByDefault(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")

	client.ActingAs(&admin).Get("/admin/dashboard").AssertOK()
}
