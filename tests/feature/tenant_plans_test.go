package feature_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/actions/tenants"
	"app/internal/features"
	"app/internal/i18n"
	"app/internal/safeurl"
	"app/internal/tenancy"
	"app/models"
)

// allowStripeFake lets Stripe API calls reach a local httptest server through
// safeurl.Transport (dial) and CheckHTTPHost (credential URL checks).
func allowStripeFake(t *testing.T, srvURL string) {
	t.Helper()
	u, err := url.Parse(srvURL)
	if err != nil {
		t.Fatal(err)
	}
	hostURL := u.Scheme + "://" + u.Host
	prev := safeurl.TestingAllow
	safeurl.TestingAllow = func(raw string) bool {
		if prev != nil && prev(raw) {
			return true
		}
		return raw == srvURL || raw == hostURL || raw == "http://"+u.Host || raw == "https://"+u.Host
	}
	t.Cleanup(func() { safeurl.TestingAllow = prev })
}

func TestPlatformCanUpdateTenantPlanAndImpersonate(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	t.Cleanup(func() { _ = tenancy.PoolFrom(client.Context()).CloseAll() })
	platform := client.ActingAs(&admin)

	platform.PostJSON(platformURL+"/platform/tenants", map[string]any{
		"code":           "acme",
		"name":           "Acme",
		"admin_name":     "Acme Admin",
		"admin_email":    "owner@acme.test",
		"admin_password": "AcmeSecret1",
	}).AssertRedirect(platformURL + "/platform/tenants/1")

	tenant := findTenant(t, client, "acme")
	path := platformURL + "/platform/tenants/" + strconv.FormatInt(tenant.ID, 10)

	// Impersonation is a platform ops tool — not a plan feature (works on free).
	issued := platform.PostJSON(path+"/impersonation", map[string]string{"email": "owner@acme.test"}).
		AssertCreated()
	token := issued.JSON[struct {
		Token string `json:"token"`
		Email string `json:"email"`
	}]()
	if token.Token == "" || token.Email != "owner@acme.test" {
		t.Fatalf("unexpected impersonation response: %+v", token)
	}

	client.NewBrowser().WithToken(token.Token).
		GetJSON(acmeURL + "/api/v1/me").
		AssertOK().
		AssertJSON(map[string]any{"email": "owner@acme.test"})

	session := platform.PostJSON(path+"/impersonation", map[string]string{
		"email": "owner@acme.test",
		"mode":  "session",
	}).AssertCreated()
	link := session.JSON[struct {
		URL string `json:"url"`
	}]()
	if !strings.HasPrefix(link.URL, acmeURL+"/impersonate/") {
		t.Fatalf("session link %q should start with %s/impersonate/", link.URL, acmeURL)
	}
	browser := client.NewBrowser()
	browser.Get(link.URL).AssertOK().AssertInertia("auth/Impersonate")
	browser.Post(link.URL, nil).AssertRedirect(acmeURL + "/dashboard")

	platform.Post(path+"/operations", url.Values{"kind": {models.OperationBackup}}).
		AssertRedirect(path)

	platform.Put(path+"/plan", url.Values{"plan": {"pro"}}).AssertRedirect(path)
	client.AssertDatabaseHas("tenants", db.Values{"id": tenant.ID, "plan": "pro"})
}

func TestImpersonationRequiresReadyTenant(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	t.Cleanup(func() { _ = tenancy.PoolFrom(client.Context()).CloseAll() })
	tenant := provisionAcme(t, client)
	if err := tenants.SetStatus(client.Context(), &tenant, models.TenantSuspended); err != nil {
		t.Fatal(err)
	}
	path := platformURL + "/platform/tenants/" + strconv.FormatInt(tenant.ID, 10)

	client.ActingAs(&admin).
		PostJSON(path+"/impersonation", map[string]string{"email": "owner@acme.test"}).
		AssertRedirect(path).
		AssertFlash("error", i18n.T(context.Background(), "impersonation.not_ready"))
}

func TestTenantPlanUpdateRecordsOperationLogChanges(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	path := "/platform/tenants/" + strconv.FormatInt(tenant.ID, 10)

	client.ActingAs(&admin).Put(platformURL+path+"/plan", url.Values{
		"plan": {"enterprise"}, "plan_expires_at": {"2027-01-31"}, "tz": {"UTC"},
	}).AssertRedirect(platformURL + path)

	logs, err := model.Query[models.OperationLog]().
		Where("path", "=", path+"/plan").
		OrderByDesc("id").
		Limit(1).
		Get(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(logs) != 1 || logs[0].Changes == nil {
		t.Fatalf("operation log changes = %+v", logs)
	}
	var payload struct {
		Before map[string]any `json:"before"`
		After  map[string]any `json:"after"`
	}
	if err := json.Unmarshal([]byte(*logs[0].Changes), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Before["plan"] != "pro" {
		t.Fatalf("before plan = %#v, want pro", payload.Before["plan"])
	}
	if payload.After["plan"] != "enterprise" {
		t.Fatalf("after plan = %#v, want enterprise", payload.After["plan"])
	}
	if payload.After["plan_expires_at"] == nil || payload.After["plan_expires_at"] == "" {
		t.Fatalf("after plan_expires_at missing: %#v", payload.After)
	}
}

func TestTenantPickersListPlansAndTenantUsers(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	t.Cleanup(func() { _ = tenancy.PoolFrom(client.Context()).CloseAll() })
	platform := client.ActingAs(&admin)

	platform.PostJSON(platformURL+"/platform/tenants", map[string]any{
		"code":           "acme",
		"name":           "Acme",
		"admin_name":     "Acme Admin",
		"admin_email":    "owner@acme.test",
		"admin_password": "AcmeSecret1",
	}).AssertRedirect(platformURL + "/platform/tenants/1")
	tenant := findTenant(t, client, "acme")

	platform.Get(platformURL+"/platform/tenants").AssertOK().
		AssertProp("plans", features.Catalog(client.Context()))
	platform.Get(platformURL+"/platform/tenants/"+strconv.FormatInt(tenant.ID, 10)).AssertOK().
		AssertPropMissing("tenant_users").
		ReloadOnly("tenant_users").
		AssertProp("tenant_users", []string{"owner@acme.test"})
}

func TestTenantPlanSurvivesTheHostCache(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	path := platformURL + "/platform/tenants/" + strconv.FormatInt(tenant.ID, 10)
	client.ActingAs(&admin).Put(path+"/plan", url.Values{"plan": {"enterprise"}}).AssertRedirect(path)

	api := apiTokenAt(t, client, acmeURL+"/api/v1/tokens", "owner@acme.test", "AcmeSecret1")
	api.GetJSON(acmeURL + "/api/v1/usage").AssertOK()
	api.GetJSON(acmeURL + "/api/v1/usage").AssertOK()
}

func TestStripeWebhookUpgradesTheTenantPlan(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	seedStripeCred(t, client, "", nil)
	stripePrices(t, client)
	tenant := provisionAcme(t, client)
	client.AssertDatabaseHas("tenants", db.Values{"id": tenant.ID, "plan": "pro"})
	if err := features.SetPlan(client.Context(), &tenant, "free", nil, nil); err != nil {
		t.Fatal(err)
	}

	stripe := client.NewBrowser()
	sendStripeEvent(t, stripe, "checkout.session.completed", map[string]any{
		"client_reference_id": "acme", "customer": "cus_1", "subscription": "sub_1",
		"metadata": map[string]any{"tenant_code": "acme", "plan": "pro"},
	})
	sendStripeEvent(t, stripe, "customer.subscription.created", map[string]any{
		"customer": "cus_1", "status": "active",
		"metadata": map[string]any{"tenant_code": "acme", "plan": "pro"},
		"items":    map[string]any{"data": []any{map[string]any{"price": map[string]any{"id": "price_pro"}}}},
	})

	client.AssertDatabaseHas("tenants", db.Values{"id": tenant.ID, "plan": "pro", "stripe_customer_id": "cus_1"})
}

func TestStripeWebhookKeepsOperatorPlanDates(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	seedStripeCred(t, client, "", nil)
	stripePrices(t, client)
	tenant := provisionAcme(t, client)
	path := platformURL + "/platform/tenants/" + strconv.FormatInt(tenant.ID, 10)

	client.ActingAs(&admin).Put(path+"/plan", url.Values{
		"plan": {"pro"}, "plan_expires_at": {"2027-01-31"}, "tz": {"UTC"},
	}).AssertRedirect(path)
	before := findTenant(t, client, "acme")
	if before.PlanExpiresAt == nil {
		t.Fatal("expected plan_expires_at")
	}

	if _, err := db.Table("tenants").Where("id", "=", tenant.ID).Update(client.Context(), db.Values{
		"stripe_customer_id": "cus_keep",
	}); err != nil {
		t.Fatal(err)
	}

	sendStripeEvent(t, client.NewBrowser(), "customer.subscription.updated", map[string]any{
		"customer": "cus_keep", "status": "active",
		"items": map[string]any{"data": []any{map[string]any{"price": map[string]any{"id": "price_pro"}}}},
	})

	after := findTenant(t, client, "acme")
	if after.Plan != "pro" {
		t.Fatalf("plan=%q", after.Plan)
	}
	if after.PlanExpiresAt == nil || !after.PlanExpiresAt.Equal(*before.PlanExpiresAt) {
		t.Fatalf("plan_expires_at changed: before=%v after=%v", before.PlanExpiresAt, after.PlanExpiresAt)
	}
	// Stripe still active: operator expiry must not drop the tenant to free.
	if after.EffectivePlan(time.Date(2028, 1, 1, 0, 0, 0, 0, time.UTC)) != "pro" {
		t.Fatalf("effective plan after expiry while stripe active = %q", after.EffectivePlan(time.Date(2028, 1, 1, 0, 0, 0, 0, time.UTC)))
	}
}

func TestStripeSubscriptionBeforeCheckoutUsesMetadata(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	seedStripeCred(t, client, "", nil)
	stripePrices(t, client)
	tenant := provisionAcme(t, client)
	if err := features.SetPlan(client.Context(), &tenant, "free", nil, nil); err != nil {
		t.Fatal(err)
	}

	stripe := client.NewBrowser()
	sendStripeEvent(t, stripe, "customer.subscription.created", map[string]any{
		"customer": "cus_early", "status": "active",
		"metadata": map[string]any{"tenant_code": "acme", "plan": "pro"},
		"items":    map[string]any{"data": []any{map[string]any{"price": map[string]any{"id": "price_pro"}}}},
	})
	client.AssertDatabaseHas("tenants", db.Values{
		"id": tenant.ID, "plan": "pro", "stripe_customer_id": "cus_early",
	})

	sendStripeEvent(t, stripe, "checkout.session.completed", map[string]any{
		"client_reference_id": "acme", "customer": "cus_early", "subscription": "sub_early",
		"metadata": map[string]any{"tenant_code": "acme", "plan": "pro"},
	})
	client.AssertDatabaseHas("tenants", db.Values{
		"id": tenant.ID, "plan": "pro", "stripe_subscription_id": "sub_early",
	})
}

func TestStripeSubscriptionWithoutTenantAsksForRetry(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	seedStripeCred(t, client, "", nil)
	stripePrices(t, client)
	provisionAcme(t, client)

	payload, err := json.Marshal(map[string]any{
		"id": "evt_orphan", "type": "customer.subscription.created",
		"data": map[string]any{"object": map[string]any{
			"customer": "cus_unknown", "status": "active",
			"items": map[string]any{"data": []any{map[string]any{"price": map[string]any{"id": "price_pro"}}}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	ts := strconv.FormatInt(date.Now(client.Context()).Unix(), 10)
	mac := hmac.New(sha256.New, []byte("whsec_test"))
	mac.Write([]byte(ts + "." + string(payload)))
	client.NewBrowser().
		WithHeader("Stripe-Signature", "t="+ts+",v1="+hex.EncodeToString(mac.Sum(nil))).
		PostBody(platformURL+"/stripe/webhook", "application/json", payload).
		AssertStatus(http.StatusServiceUnavailable)
}

func sendStripeEvent(t *testing.T, client *laraveltest.Client, kind string, object map[string]any) {
	t.Helper()
	payload, err := json.Marshal(map[string]any{"id": "evt_" + kind, "type": kind, "data": map[string]any{"object": object}})
	if err != nil {
		t.Fatal(err)
	}
	ts := strconv.FormatInt(date.Now(client.Context()).Unix(), 10)
	mac := hmac.New(sha256.New, []byte("whsec_test"))
	mac.Write([]byte(ts + "." + string(payload)))
	client.WithHeader("Stripe-Signature", "t="+ts+",v1="+hex.EncodeToString(mac.Sum(nil))).
		PostBody(platformURL+"/stripe/webhook", "application/json", payload).
		AssertOK()
}

func TestStripeWebhookPassesTheIPAllowlist(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	seedStripeCred(t, client, "", nil)
	provisionAcme(t, client)
	if err := model.Create(client.Context(), &models.IPAllowlistEntry{CIDR: "203.0.113.7"}); err != nil {
		t.Fatal(err)
	}

	client.NewBrowser().Get(platformURL + "/login").AssertForbidden()
	sendStripeEvent(t, client.NewBrowser(), "checkout.session.completed", map[string]any{
		"client_reference_id": "acme", "customer": "cus_1",
	})
	client.AssertDatabaseHas("tenants", db.Values{"code": "acme", "stripe_customer_id": "cus_1"})
}

func TestAPIRespectsTheIPAllowlistOnPlansThatIncludeIt(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	tenantCtx, err := tenancy.Enter(client.Context(), tenant)
	if err != nil {
		t.Fatal(err)
	}
	if err := model.Create(tenantCtx, &models.IPAllowlistEntry{CIDR: "203.0.113.7"}); err != nil {
		t.Fatal(err)
	}

	// Pro has no allowlist: entries kept from an earlier plan aren't enforced.
	client.NewBrowser().WithIP("198.51.100.1").
		PostJSON(acmeURL+"/api/v1/tokens", map[string]string{
			"email": "owner@acme.test", "password": "AcmeSecret1",
		}).AssertOK()

	if err := features.SetPlan(client.Context(), &tenant, "enterprise", nil, nil); err != nil {
		t.Fatal(err)
	}
	client.NewBrowser().WithIP("198.51.100.1").
		PostJSON(acmeURL+"/api/v1/tokens", map[string]string{
			"email": "owner@acme.test", "password": "AcmeSecret1",
		}).AssertForbidden()

	client.NewBrowser().WithIP("203.0.113.7").
		PostJSON(acmeURL+"/api/v1/tokens", map[string]string{
			"email": "owner@acme.test", "password": "AcmeSecret1",
		}).AssertOK()
}

func TestTrustedProxiesHonourForwardedForOnAllowlist(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", laraveltest.Env(map[string]string{
		"TRUSTED_PROXIES": "10.0.0.0/8",
	}))
	if err := model.Create(client.Context(), &models.IPAllowlistEntry{CIDR: "203.0.113.7"}); err != nil {
		t.Fatal(err)
	}

	client.NewBrowser().WithIP("198.51.100.1").Get("/login").AssertForbidden()
	client.NewBrowser().WithIP("10.0.0.5").
		WithHeader("X-Forwarded-For", "203.0.113.7").
		Get("/login").AssertOK()
	client.NewBrowser().WithIP("10.0.0.5").
		WithHeader("X-Forwarded-For", "198.51.100.1").
		Get("/login").AssertForbidden()
	// Untrusted peer: forged X-Forwarded-For must not bypass the allowlist.
	client.NewBrowser().WithIP("198.51.100.1").
		WithHeader("X-Forwarded-For", "203.0.113.7").
		Get("/login").AssertForbidden()
}

func TestAPIRequiresTheApiPlanFeature(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	if err := features.SaveMatrix(client.Context(), map[string][]string{
		"free":       {"articles"},
		"pro":        {"articles", "backups"},
		"enterprise": {"articles", "backups"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := features.SetPlan(client.Context(), &tenant, "free", nil, nil); err != nil {
		t.Fatal(err)
	}

	client.NewBrowser().PostJSON(acmeURL+"/api/v1/tokens", map[string]string{
		"email": "owner@acme.test", "password": "AcmeSecret1",
	}).AssertForbidden()
}

func TestArticlesFeatureGatesAccessAndUsageFollowsTheAPI(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	if err := features.SaveMatrix(client.Context(), map[string][]string{
		"free":       {"api"},
		"pro":        {"articles", "api", "backups"},
		"enterprise": {"articles", "api", "backups"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := features.SetPlan(client.Context(), &tenant, "free", nil, nil); err != nil {
		t.Fatal(err)
	}

	acme := client.NewBrowser()
	acme.Post(acmeURL+"/login", url.Values{"email": {"owner@acme.test"}, "password": {"AcmeSecret1"}}).
		AssertRedirect(acmeURL + "/dashboard")
	acme.Get(acmeURL + "/articles").AssertForbidden()
	acme.Get(acmeURL + "/usage").AssertOK()

	sawAPI, sawArticles, sawUsage := false, false, false
	acme.Get(acmeURL + "/dashboard").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Each("menus", func(item *webtest.JSON) {
			item.Where("href", func(href string) bool {
				switch href {
				case "/api-tokens":
					sawAPI = true
				case "/articles":
					sawArticles = true
				case "/usage":
					sawUsage = true
				}
				return true
			})
			item.Etc()
		})
		props.Etc()
	})
	if sawArticles {
		t.Fatal("articles menu should hide without the articles plan feature")
	}
	if !sawUsage {
		t.Fatal("usage menu should show with the api plan feature")
	}
	if !sawAPI {
		t.Fatal("api-tokens menu should stay when the api plan feature is on")
	}

	api := apiTokenAt(t, client, acmeURL+"/api/v1/tokens", "owner@acme.test", "AcmeSecret1")
	api.GetJSON(acmeURL + "/api/v1/articles").AssertForbidden()
	api.GetJSON(acmeURL + "/api/v1/usage").AssertOK()
}

func TestPasskeysUseTheTenantHost(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	provisionAcme(t, client)

	acme := client.NewBrowser()
	acme.Post(acmeURL+"/login", url.Values{"email": {"owner@acme.test"}, "password": {"AcmeSecret1"}}).
		AssertRedirect(acmeURL + "/dashboard")
	acme.PostJSON(acmeURL+"/profile/passkeys/options", map[string]any{"current_password": "AcmeSecret1"}).
		AssertOK().
		AssertJSONPath("publicKey.rp.id", "acme.tenants.test")
}

func TestPasskeyLoginOptionsDoNotRevealAccountsAndAreRateLimited(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	unavailable := i18n.T(context.Background(), "passkeys.unavailable")

	client.PostJSON("/passkeys/login/options", map[string]any{"email": "nobody@example.com"}).
		AssertInvalidMessage("email", unavailable)
	client.PostJSON("/passkeys/login/options", map[string]any{"email": "admin@example.com"}).
		AssertInvalidMessage("email", unavailable)
	for range 8 {
		client.PostJSON("/passkeys/login/options", map[string]any{"email": "nobody@example.com"})
	}
	client.PostJSON("/passkeys/login/options", map[string]any{"email": "nobody@example.com"}).
		AssertInvalidMessage("email", i18n.T(context.Background(), "auth.login_throttled"))
}

var stripeCatalogPrices = map[string]string{
	"price_team":       "usd",
	"price_pro":        "usd",
	"price_enterprise": "usd",
	"price_seats":      "usd",
	"price_support":    "usd",
	"price_other":      "usd",
	"price_retired":    "usd",
	"price_cny":        "cny",
}

// writeStripePriceJSON answers GET /v1/prices and GET /v1/prices/:id for catalog selects.
func writeStripePriceJSON(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodGet {
		return false
	}
	if r.URL.Path == "/v1/prices" {
		_, _ = w.Write([]byte(`{"data":[
			{"id":"price_team","currency":"usd","unit_amount":2900,"nickname":"Team","product":{"name":"Team"},"recurring":{"interval":"month"}},
			{"id":"price_pro","currency":"usd","unit_amount":2000,"nickname":"Pro","product":{"name":"Pro"},"recurring":{"interval":"month"}},
			{"id":"price_enterprise","currency":"usd","unit_amount":5000,"nickname":"Enterprise","product":{"name":"Enterprise"},"recurring":{"interval":"month"}},
			{"id":"price_seats","currency":"usd","unit_amount":500,"nickname":"Seats","product":{"name":"Seats"},"recurring":{"interval":"month"}},
			{"id":"price_support","currency":"usd","unit_amount":1000,"nickname":"Support","product":{"name":"Support"},"recurring":{"interval":"month"}},
			{"id":"price_cny","currency":"cny","unit_amount":9900,"nickname":"CNY","product":{"name":"CNY plan"},"recurring":{"interval":"month"}}
		]}`))
		return true
	}
	if id, ok := strings.CutPrefix(r.URL.Path, "/v1/prices/"); ok && id != "" {
		currency, known := stripeCatalogPrices[id]
		if !known {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"message":"No such price"}}`))
			return true
		}
		_, _ = w.Write([]byte(`{"id":` + strconv.Quote(id) + `,"currency":` + strconv.Quote(currency) +
			`,"unit_amount":1000,"nickname":"","product":{"name":"Test"},"recurring":{"interval":"month"}}`))
		return true
	}
	return false
}

// fakeStripe serves Checkout and Portal sessions and records what each was asked for.
// Call seedStripeCred(t, client, apiBase, nil) after creating the test client.
func fakeStripe(t *testing.T) (posted map[string]url.Values, apiBase string) {
	t.Helper()
	got := map[string]url.Values{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if writeStripePriceJSON(w, r) {
			return
		}
		_ = r.ParseForm()
		got[r.URL.Path] = r.PostForm
		_, _ = w.Write([]byte(`{"id":"cs_test","url":"https://stripe.test/session"}`))
	}))
	t.Cleanup(srv.Close)
	allowStripeFake(t, srv.URL)
	return got, srv.URL
}

func TestStripeCheckoutSendsTheBrowserToStripeAndBackToBilling(t *testing.T) {
	t.Parallel()
	stripe, apiBase := fakeStripe(t)
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	seedStripeCred(t, client, apiBase, nil)
	stripePrices(t, client)
	provisionAcme(t, client)
	acme := client.NewBrowser()
	acme.Post(acmeURL+"/login", url.Values{"email": {"owner@acme.test"}, "password": {"AcmeSecret1"}}).
		AssertRedirect(acmeURL + "/dashboard")

	acme.WithHeader("X-Inertia", "true").Post(acmeURL+"/billing/checkout", url.Values{"plan": {"enterprise"}}).
		AssertStatus(http.StatusConflict).
		AssertHeader("X-Inertia-Location", "https://stripe.test/session")
	sent := stripe["/v1/checkout/sessions"]
	if sent.Get("line_items[0][price]") != "price_enterprise" {
		t.Fatalf("price=%q", sent.Get("line_items[0][price]"))
	}
	if sent.Get("success_url") != acmeURL+"/billing?status=success" || sent.Get("cancel_url") != acmeURL+"/billing" {
		t.Fatalf("return urls: success=%q cancel=%q", sent.Get("success_url"), sent.Get("cancel_url"))
	}
	if sent.Get("metadata[tenant_code]") != "acme" || sent.Get("subscription_data[metadata][tenant_code]") != "acme" {
		t.Fatalf("tenant metadata missing: %v", sent)
	}
	if sent.Get("metadata[plan]") != "enterprise" || sent.Get("subscription_data[metadata][plan]") != "enterprise" {
		t.Fatalf("plan metadata missing: %v", sent)
	}

	acme.Post(acmeURL+"/billing/checkout", url.Values{"plan": {"pro"}}).
		AssertRedirect("https://stripe.test/session")
}

func TestStripeCheckoutRefusesASecondSubscription(t *testing.T) {
	t.Parallel()
	_, apiBase := fakeStripe(t)
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	seedStripeCred(t, client, apiBase, nil)
	stripePrices(t, client)
	tenant := provisionAcme(t, client)
	sub := "sub_live"
	if err := model.Update(client.Context(), &tenant, db.Values{
		"stripe_customer_id": "cus_1", "stripe_subscription_id": sub, "stripe_status": "active",
	}); err != nil {
		t.Fatal(err)
	}
	acme := client.NewBrowser()
	acme.Post(acmeURL+"/login", url.Values{"email": {"owner@acme.test"}, "password": {"AcmeSecret1"}}).
		AssertRedirect(acmeURL + "/dashboard")
	acme.Post(acmeURL+"/billing/checkout", url.Values{"plan": {"pro"}}).AssertInvalid("plan")
}

func TestStaleStripeSubscriptionEventsAreIgnored(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	seedStripeCred(t, client, "", nil)
	stripePrices(t, client)
	tenant := provisionAcme(t, client)
	if err := model.Update(client.Context(), &tenant, db.Values{
		"plan": "pro", "stripe_customer_id": "cus_keep", "stripe_subscription_id": "sub_keep", "stripe_status": "active",
	}); err != nil {
		t.Fatal(err)
	}

	sendStripeEvent(t, client.NewBrowser(), "customer.subscription.deleted", map[string]any{
		"id": "sub_stale", "customer": "cus_keep", "status": "canceled",
		"items": map[string]any{"data": []any{}},
	})
	client.AssertDatabaseHas("tenants", db.Values{
		"id": tenant.ID, "plan": "pro", "stripe_subscription_id": "sub_keep", "stripe_status": "active",
	})
}

func TestLateStripeUpdatedAfterDeleteIsIgnored(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	seedStripeCred(t, client, "", nil)
	stripePrices(t, client)
	tenant := provisionAcme(t, client)
	if err := model.Update(client.Context(), &tenant, db.Values{
		"plan": "pro", "stripe_customer_id": "cus_late", "stripe_subscription_id": "sub_late", "stripe_status": "active",
	}); err != nil {
		t.Fatal(err)
	}

	stripe := client.NewBrowser()
	sendStripeEvent(t, stripe, "customer.subscription.deleted", map[string]any{
		"id": "sub_late", "customer": "cus_late", "status": "canceled",
		"items": map[string]any{"data": []any{}},
	})
	client.AssertDatabaseHas("tenants", db.Values{"id": tenant.ID, "plan": "free"})

	sendStripeEvent(t, stripe, "customer.subscription.updated", map[string]any{
		"id": "sub_late", "customer": "cus_late", "status": "active",
		"items": map[string]any{"data": []any{map[string]any{"price": map[string]any{"id": "price_pro"}}}},
	})
	after := findTenant(t, client, "acme")
	if after.Plan != "free" {
		t.Fatalf("late updated reactivated plan=%q", after.Plan)
	}
	if after.StripeSubscriptionID != nil && *after.StripeSubscriptionID != "" {
		t.Fatalf("late updated re-linked subscription %q", *after.StripeSubscriptionID)
	}
}

func TestStripeInactiveStatusesDropToFree(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	seedStripeCred(t, client, "", nil)
	stripePrices(t, client)
	tenant := provisionAcme(t, client)

	for _, status := range []string{"incomplete_expired", "paused"} {
		t.Run(status, func(t *testing.T) {
			if err := model.Update(client.Context(), &tenant, db.Values{
				"plan": "pro", "stripe_customer_id": "cus_" + status,
				"stripe_subscription_id": "sub_" + status, "stripe_status": "active",
			}); err != nil {
				t.Fatal(err)
			}
			sendStripeEvent(t, client.NewBrowser(), "customer.subscription.updated", map[string]any{
				"id": "sub_" + status, "customer": "cus_" + status, "status": status,
				"items": map[string]any{"data": []any{map[string]any{"price": map[string]any{"id": "price_pro"}}}},
			})
			after := findTenant(t, client, "acme")
			if after.Plan != "free" {
				t.Fatalf("plan=%q after %s", after.Plan, status)
			}
			if status == "incomplete_expired" {
				if after.StripeSubscriptionID != nil && *after.StripeSubscriptionID != "" {
					t.Fatalf("subscription still linked after incomplete_expired")
				}
			} else if after.StripeSubscriptionID == nil || *after.StripeSubscriptionID != "sub_"+status {
				t.Fatalf("paused should keep subscription id, got %v", after.StripeSubscriptionID)
			}
		})
	}
}

func TestStripePortalReturnsToBilling(t *testing.T) {
	t.Parallel()
	stripe, apiBase := fakeStripe(t)
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	seedStripeCred(t, client, apiBase, nil)
	stripePrices(t, client)
	tenant := provisionAcme(t, client)
	if _, err := db.Table("tenants").Where("id", "=", tenant.ID).Update(client.Context(), db.Values{"stripe_customer_id": "cus_1"}); err != nil {
		t.Fatal(err)
	}
	acme := client.NewBrowser()
	acme.Post(acmeURL+"/login", url.Values{"email": {"owner@acme.test"}, "password": {"AcmeSecret1"}}).
		AssertRedirect(acmeURL + "/dashboard")

	acme.WithHeader("X-Inertia", "true").Post(acmeURL+"/billing/portal", nil).
		AssertStatus(http.StatusConflict).
		AssertHeader("X-Inertia-Location", "https://stripe.test/session")
	sent := stripe["/v1/billing_portal/sessions"]
	if sent.Get("customer") != "cus_1" || sent.Get("return_url") != acmeURL+"/billing" {
		t.Fatalf("portal request: %v", sent)
	}
}

// stripePrices sells pro and enterprise through Stripe.
func stripePrices(t *testing.T, client *laraveltest.Client) {
	t.Helper()
	for slug, price := range map[string]string{"pro": "price_pro", "enterprise": "price_enterprise"} {
		if _, err := model.Query[models.Plan]().Where("slug", "=", slug).
			Update(client.Context(), db.Values{"stripe_price": price}); err != nil {
			t.Fatal(err)
		}
	}
	features.Invalidate(client.Context())
}
