package sms_test

import (
	"context"
	"encoding/json/v2"
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/actions"
	"app/internal/i18n"
	"app/internal/tenancy"
	"app/models"
	"app/modules/settings"
	"app/modules/sms"
	"app/tests"
)

const (
	number     = "13800138000"
	e164Number = "+8613800138000"
	newSecret  = "Zx9-Quartz-Lantern-42"
)

// saveGateway stores an Aliyun gateway in Settings. base is "/admin" for a
// single-console install or PlatformURL+"/platform" when tenancy is on.
func saveGateway(t *testing.T, admin *laraveltest.Client, base string, extra map[string]any) {
	t.Helper()
	form := map[string]any{
		"driver":                   "aliyun",
		"sign_name":                "Acme",
		"code_template":            "SMS_1000",
		"alert_template":           "SMS_2000",
		"default_country":          "86",
		"login":                    true,
		"password_reset":           true,
		"aliyun_access_key_id":     "LTAI-demo",
		"aliyun_access_key_secret": "aliyun-secret",
	}
	for k, v := range extra {
		form[k] = v
	}
	admin.PutJSON(base+"/settings/sms-gateway", form).AssertRedirect(base + "/settings")
}

// gateway answers every Aliyun request as accepted and records it.
func gateway(client *laraveltest.Client) *httpclienttest.Fake {
	return httpclienttest.New(client).PreventStrayRequests().
		Respond("dysmsapi.aliyuncs.com/*", httpclienttest.JSON(map[string]any{"Code": "OK", "Message": "OK"}))
}

func form(t *testing.T, req *httpclienttest.Request) url.Values {
	t.Helper()
	values, err := url.ParseQuery(string(req.Body))
	if err != nil {
		t.Fatal(err)
	}
	return values
}

// lastCode is the verification code in the most recent text.
func lastCode(t *testing.T, api *httpclienttest.Fake) string {
	t.Helper()
	sent := api.Sent()
	if len(sent) == 0 {
		t.Fatal("nothing was texted")
	}
	var params map[string]string
	if err := json.Unmarshal([]byte(form(t, sent[len(sent)-1]).Get("TemplateParam")), &params); err != nil {
		t.Fatal(err)
	}
	return params["code"]
}

// bound gives user a verified number, as the Profile form would.
func bound(t *testing.T, ctx context.Context, user models.User, phone string) {
	t.Helper()
	row := sms.Phone{UserID: user.ID, Phone: phone, VerifiedAt: date.Now(ctx)}
	if err := model.Create(ctx, &row); err != nil {
		t.Fatal(err)
	}
}

func TestAdminBindsANumberWithACodeTextedToIt(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	saveGateway(t, client.ActingAs(&admin), "/admin", nil)
	api := gateway(client)
	acting := client.ActingAs(&admin)

	acting.Post("/admin/profile/phone/code", url.Values{"phone": {"138 0013 8000"}}).AssertRedirect("/admin/profile")
	api.AssertSentCount(1)
	if sent := form(t, api.Sent()[0]); sent.Get("PhoneNumbers") != number || sent.Get("TemplateCode") != "SMS_1000" || sent.Get("SignName") != "Acme" {
		t.Fatalf("sent %v", sent)
	}

	acting.Put("/admin/profile/phone", url.Values{"phone": {number}, "code": {"wrong"}}).AssertInvalid("code")
	client.AssertDatabaseMissing("sms_phones", db.Values{"user_id": admin.ID})

	acting.Put("/admin/profile/phone", url.Values{"phone": {number}, "code": {lastCode(t, api)}}).AssertRedirect("/admin/profile")
	client.AssertDatabaseHas("sms_phones", db.Values{"user_id": admin.ID, "phone": e164Number})

	page := acting.Get("/admin/profile").AssertOK()
	section := tests.Section(t, page, "sms")
	if section["has_phone"] != true || section["phone"] != "+86138****8000" || strings.Contains(page.Body, number) {
		t.Fatalf("section = %v", section)
	}

	acting.Delete("/admin/profile/phone").AssertRedirect("/admin/profile")
	client.AssertDatabaseMissing("sms_phones", db.Values{"user_id": admin.ID})
}

func TestACodeCannotBindANumberAnotherAccountHolds(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	saveGateway(t, client.ActingAs(&admin), "/admin", nil)
	editor := tests.UserWith(t, client, "editor@example.com", "settings.view")
	bound(t, client.Context(), editor, e164Number)
	api := gateway(client)
	acting := client.ActingAs(&admin)

	acting.Post("/admin/profile/phone/code", url.Values{"phone": {number}}).AssertRedirect("/admin/profile")
	acting.Put("/admin/profile/phone", url.Values{"phone": {number}, "code": {lastCode(t, api)}}).AssertInvalid("phone")

	client.AssertDatabaseHas("sms_phones", db.Values{"user_id": editor.ID})
	client.AssertDatabaseMissing("sms_phones", db.Values{"user_id": admin.ID})
}

func TestSignInWithACodeTextedToTheAccountsNumber(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	saveGateway(t, client.ActingAs(&admin), "/admin", nil)
	bound(t, client.Context(), admin, e164Number)
	api := gateway(client)
	guest := client.NewBrowser()

	guest.From("/login").Post("/sms/login/code", url.Values{"phone": {"138-0013-8000"}}).AssertRedirectBack().
		AssertFlash("status", "If that number is registered, we've texted it a code.")
	api.AssertSentCount(1)
	code := lastCode(t, api)

	guest.Post("/sms/login", url.Values{"phone": {number}, "code": {code}}).AssertRedirect("/admin/dashboard")
	guest.Get("/admin/dashboard").AssertOK()

	client.NewBrowser().Post("/sms/login", url.Values{"phone": {number}, "code": {code}}).AssertInvalid("code")
}

func TestAnUnregisteredNumberIsAnsweredTheSameAndNothingIsTexted(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	saveGateway(t, client.ActingAs(&admin), "/admin", nil)
	api := gateway(client)

	client.NewBrowser().From("/login").Post("/sms/login/code", url.Values{"phone": {number}}).AssertRedirectBack().
		AssertFlash("status", "If that number is registered, we've texted it a code.")
	api.AssertNothingSent()

	client.NewBrowser().Post("/sms/login", url.Values{"phone": {number}, "code": {"123456"}}).AssertInvalid("code")
}

func TestADisabledAccountIsNotTexted(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	saveGateway(t, client.ActingAs(&admin), "/admin", nil)
	bound(t, client.Context(), admin, e164Number)
	if err := model.Update(client.Context(), &admin, db.Values{"disabled_at": date.Now(client.Context())}); err != nil {
		t.Fatal(err)
	}
	api := gateway(client)

	client.NewBrowser().From("/login").Post("/sms/login/code", url.Values{"phone": {number}}).AssertRedirectBack()

	api.AssertNothingSent()
}

func TestWrongCodesNeverSignIn(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	saveGateway(t, client.ActingAs(&admin), "/admin", nil)
	bound(t, client.Context(), admin, e164Number)
	api := gateway(client)
	guest := client.NewBrowser()
	guest.From("/login").Post("/sms/login/code", url.Values{"phone": {number}}).AssertRedirectBack()
	code := lastCode(t, api)

	for range 5 {
		guest.Post("/sms/login", url.Values{"phone": {number}, "code": {"wrong"}}).AssertInvalid("code")
	}

	guest.Post("/sms/login", url.Values{"phone": {number}, "code": {code}}).AssertInvalid("code")
	guest.Get("/admin/dashboard").AssertRedirect("/login")
}

func TestAskingForCodesIsRateLimited(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	saveGateway(t, client.ActingAs(&admin), "/admin", nil)
	bound(t, client.Context(), admin, e164Number)
	api := gateway(client)
	guest := client.NewBrowser().From("/login")

	guest.Post("/sms/login/code", url.Values{"phone": {number}}).AssertRedirectBack()
	guest.Post("/sms/login/code", url.Values{"phone": {number}}).AssertInvalid("phone")

	api.AssertSentCount(1)
}

func TestAGatewayFailureIsReportedWithoutLeavingACodeBehind(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	saveGateway(t, client.ActingAs(&admin), "/admin", nil)
	bound(t, client.Context(), admin, e164Number)
	httpclienttest.New(client).Respond("dysmsapi.aliyuncs.com/*", httpclienttest.FailedConnection())

	client.NewBrowser().From("/login").Post("/sms/login/code", url.Values{"phone": {number}}).AssertInvalid("phone")
}

func TestSignInByTextIsOffUntilSMSLoginIsSet(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	acting := client.ActingAs(&admin)
	saveGateway(t, acting, "/admin", map[string]any{"login": false})
	bound(t, client.Context(), admin, e164Number)
	api := gateway(client)

	if _, ok := tests.FindSection(client.NewBrowser().Get("/login").AssertOK(), "sms"); ok {
		t.Fatal("the login page offers SMS")
	}
	client.NewBrowser().Post("/sms/login/code", url.Values{"phone": {number}}).AssertNotFound()
	client.NewBrowser().Post("/sms/login", url.Values{"phone": {number}, "code": {"123456"}}).AssertNotFound()
	api.AssertNothingSent()

	saveGateway(t, acting, "/admin", map[string]any{"login": true})
	if _, ok := tests.FindSection(client.NewBrowser().Get("/login").AssertOK(), "sms"); !ok {
		t.Fatal("the login page lacks the SMS section")
	}
}

func TestNothingIsOfferedWithoutAGateway(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")

	for _, path := range []string{"/login", "/forgot-password"} {
		if _, ok := tests.FindSection(client.NewBrowser().Get(path).AssertOK(), "sms"); ok {
			t.Errorf("%s offers SMS", path)
		}
	}
	client.NewBrowser().Post("/sms/login/code", url.Values{"phone": {number}}).AssertNotFound()
	if _, ok := tests.FindSection(client.ActingAs(&admin).Get("/admin/profile").AssertOK(), "sms"); ok {
		t.Error("Profile offers a number form")
	}
}

func TestResetAPasswordWithACodeTextedToTheAccountsNumber(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	saveGateway(t, client.ActingAs(&admin), "/admin", nil)
	bound(t, client.Context(), admin, e164Number)
	api := gateway(client)
	guest := client.NewBrowser().From("/forgot-password")

	if _, ok := tests.FindSection(guest.Get("/forgot-password").AssertOK(), "sms"); !ok {
		t.Fatal("the page lacks the SMS section")
	}
	guest.Post("/sms/password/code", url.Values{"phone": {number}}).AssertRedirectBack()
	code := lastCode(t, api)
	guest.Put("/sms/password", url.Values{
		"phone": {number}, "code": {"wrong"}, "password": {newSecret}, "password_confirmation": {newSecret},
	}).AssertInvalid("code")
	guest.Put("/sms/password", url.Values{
		"phone": {number}, "code": {code}, "password": {"short"}, "password_confirmation": {"short"},
	}).AssertInvalid("password")

	guest.Put("/sms/password", url.Values{
		"phone": {number}, "code": {code}, "password": {newSecret}, "password_confirmation": {newSecret},
	}).AssertRedirect("/login").AssertFlash("status", "Your password has been reset.")

	client.NewBrowser().Post("/login", url.Values{"email": {"admin@example.com"}, "password": {newSecret}}).AssertRedirect("/admin/dashboard")
	client.NewBrowser().Put("/sms/password", url.Values{
		"phone": {number}, "code": {code}, "password": {"Another-Secret-77"}, "password_confirmation": {"Another-Secret-77"},
	}).AssertInvalid("code")
}

func TestPasswordResetByTextCanBeSwitchedOff(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	saveGateway(t, client.ActingAs(&admin), "/admin", map[string]any{"password_reset": false})
	bound(t, client.Context(), admin, e164Number)

	client.NewBrowser().Post("/sms/password/code", url.Values{"phone": {number}}).AssertNotFound()
	if _, ok := tests.FindSection(client.NewBrowser().Get("/forgot-password").AssertOK(), "sms"); ok {
		t.Fatal("the page offers SMS")
	}
}

func TestACodeOpensOnlyTheWorkspaceItWasAskedIn(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com", tests.TenancyOn, tests.TenantStorage(t))
	saveGateway(t, client.ActingAs(&admin), tests.PlatformURL+"/platform", nil)
	acme := tests.ProvisionAcme(t, client)
	acmeCtx, err := tenancy.Enter(client.Context(), acme)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := model.Query[models.User]().Where("email", "=", "owner@acme.test").First(acmeCtx)
	if err != nil {
		t.Fatal(err)
	}
	bound(t, client.Context(), admin, e164Number)
	bound(t, acmeCtx, owner, e164Number)
	api := gateway(client)

	acmeGuest := client.NewBrowser()
	acmeGuest.From(tests.AcmeURL+"/login").Post(tests.AcmeURL+"/sms/login/code", url.Values{"phone": {number}}).AssertRedirectBack()
	code := lastCode(t, api)

	client.NewBrowser().Post(tests.PlatformURL+"/sms/login", url.Values{"phone": {number}, "code": {code}}).AssertInvalid("code")
	acmeGuest.Post(tests.AcmeURL+"/sms/login", url.Values{"phone": {number}, "code": {code}}).AssertRedirect(tests.AcmeURL + "/admin/dashboard")
}

func TestAdminSavesTheWorkspaceAlertNumberAndAlertsAreTextedToIt(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	saveGateway(t, client.ActingAs(&admin), "/admin", nil)
	api := gateway(client)
	acting := client.ActingAs(&admin)

	actions.NotifyWorkspaceGroup(client.Context(), models.NotifyPlanEnding, i18n.Literal("Plan ending soon"), i18n.Literal("Your pro plan ends soon."))
	api.AssertNothingSent()
	acting.Post("/admin/settings/sms/test", nil).AssertFlash("error", "Save an SMS alert number first.")

	acting.Put("/admin/settings/sms", url.Values{"phone": {"138 0013 8000"}}).AssertRedirect("/admin/settings")
	client.AssertDatabaseHas("settings", db.Values{"key": sms.KeyAlertPhone, "value": e164Number})
	if section := tests.Section(t, acting.Get("/admin/settings").AssertOK(), "sms"); section["alerts"].(map[string]any)["phone"] != e164Number {
		t.Fatalf("section = %v", section)
	}

	actions.NotifyWorkspaceGroup(client.Context(), models.NotifyPlanEnding, i18n.Literal("Plan ending soon"), i18n.Literal("Your pro plan ends soon."))
	api.AssertSentCount(1)
	sent := form(t, api.Sent()[0])
	var params map[string]string
	if err := json.Unmarshal([]byte(sent.Get("TemplateParam")), &params); err != nil {
		t.Fatal(err)
	}
	if sent.Get("PhoneNumbers") != number || sent.Get("TemplateCode") != "SMS_2000" ||
		params["title"] != "Plan ending soon" || params["body"] != "Your pro plan ends s" {
		t.Fatalf("sent %v", sent)
	}

	acting.Post("/admin/settings/sms/test", nil).AssertFlash("status", "Test message sent.")
	api.AssertSentCount(2)

	acting.Put("/admin/settings/sms", url.Values{"phone": {""}}).AssertRedirect("/admin/settings")
	actions.NotifyWorkspaceGroup(client.Context(), models.NotifyPlanEnding, i18n.Literal("Plan ending soon"), i18n.Literal("Your pro plan ends soon."))
	api.AssertSentCount(2)
}

func TestTheAlertNumberMustBeValidAndOnlyManagersChangeIt(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	saveGateway(t, client.ActingAs(&admin), "/admin", nil)
	client.ActingAs(&admin).Put("/admin/settings/sms", url.Values{"phone": {"not a number"}}).AssertInvalid("phone")

	editor := tests.UserWith(t, client, "editor@example.com", "settings.view")
	client.ActingAs(&editor).Put("/admin/settings/sms", url.Values{"phone": {number}}).AssertForbidden()
	client.ActingAs(&editor).Post("/admin/settings/sms/test", nil).AssertForbidden()
}

func TestOnlySecurityManagersChangeTheSMSGateway(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	saveGateway(t, client.ActingAs(&admin), "/admin", nil)

	settingsOnly := tests.UserWith(t, client, "settings@example.com", "settings.view", "settings.manage")
	client.ActingAs(&settingsOnly).PutJSON("/admin/settings/sms-gateway", map[string]any{
		"driver": "aliyun", "sign_name": "Nope", "login": true, "password_reset": true,
		"aliyun_access_key_id": "x", "aliyun_access_key_secret": "y",
		"code_template": "SMS_1000", "alert_template": "SMS_2000", "default_country": "86",
	}).AssertForbidden()
	client.ActingAs(&settingsOnly).Put("/admin/settings/sms", url.Values{"phone": {number}}).AssertRedirect("/admin/settings")

	security := tests.UserWith(t, client, "security@example.com", "settings.view", "security.manage")
	client.ActingAs(&security).PutJSON("/admin/settings/sms-gateway", map[string]any{
		"driver": "aliyun", "sign_name": "SecureCo", "login": true, "password_reset": true,
		"aliyun_access_key_id": "LTAI-sec", "aliyun_access_key_secret": "sec-secret",
		"code_template": "SMS_1000", "alert_template": "SMS_2000", "default_country": "86",
	}).AssertRedirect("/admin/settings")
	client.AssertDatabaseHas("settings", db.Values{"key": "sms_sign_name", "value": "SecureCo"})
}

func TestAFailedTenantOperationIsTextedToTheOperators(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	saveGateway(t, client.ActingAs(&admin), "/admin", nil)
	client.ActingAs(&admin).Put("/admin/settings/sms", url.Values{"phone": {"13900139000"}}).AssertRedirect("/admin/settings")
	if err := settings.Put(client.Context(), sms.KeyAlertPhone+"."+models.NotifyPlanEnding, "+8613700137000"); err != nil {
		t.Fatal(err)
	}
	api := gateway(client)

	actions.NotifyOperatorsGroup(client.Context(), models.NotifyOperationFailed, i18n.Literal("Tenant operation failed"), i18n.Literal("backup on acme failed"))
	actions.NotifyOperatorsGroup(client.Context(), models.NotifyPlanEnding, i18n.Literal("Plan ending soon"), i18n.Literal("acme's plan ends"))

	api.AssertSentCount(2)
	if got := form(t, api.Sent()[0]).Get("PhoneNumbers"); got != "13900139000" {
		t.Errorf("the default number is %s", got)
	}
	if got := form(t, api.Sent()[1]).Get("PhoneNumbers"); got != "13700137000" {
		t.Errorf("the alert's own number is %s", got)
	}
}

func TestTheFormIgnoresAnUnknownAlertType(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	saveGateway(t, client.ActingAs(&admin), "/admin", nil)
	client.ActingAs(&admin).PutJSON("/admin/settings/sms", map[string]any{
		"phone":  number,
		"alerts": []map[string]any{{"alert": "nonsense", "phone": number}},
	}).AssertRedirect("/admin/settings")
	client.AssertDatabaseMissing("settings", db.Values{"key": sms.KeyAlertPhone + ".nonsense"})
}

func TestEmptySettingsLeavesTheGatewayOff(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	api := gateway(client)
	acting := client.ActingAs(&admin)

	page := acting.Get("/admin/settings").AssertOK()
	section := tests.Section(t, page, "sms")
	g, _ := section["gateway"].(map[string]any)
	if g == nil || g["driver"] != "" {
		t.Fatalf("expected empty Settings gateway, got %v", section["gateway"])
	}
	if _, ok := g["from_env"]; ok {
		t.Fatalf("from_env should not appear: %v", g)
	}

	acting.Put("/admin/settings/sms", url.Values{"phone": {number}}).AssertRedirect("/admin/settings")
	actions.NotifyWorkspaceGroup(client.Context(), models.NotifyPlanEnding, i18n.Literal("Plan ending soon"), i18n.Literal("body"))
	api.AssertNothingSent()

	saveGateway(t, acting, "/admin", map[string]any{
		"sign_name":                "SettingsCo",
		"aliyun_access_key_id":     "LTAI-settings",
		"aliyun_access_key_secret": "settings-secret",
	})
	client.AssertDatabaseHas("settings", db.Values{"key": "sms_driver", "value": "aliyun"})
	client.AssertDatabaseMissing("settings", db.Values{"key": "sms_aliyun_access_key_secret", "value": "settings-secret"})

	actions.NotifyWorkspaceGroup(client.Context(), models.NotifyPlanEnding, i18n.Literal("Plan ending soon"), i18n.Literal("body"))
	api.AssertSentCount(1)
	if got := form(t, api.Sent()[0]).Get("SignName"); got != "SettingsCo" {
		t.Fatalf("SignName = %q, want SettingsCo from Settings", got)
	}
}
