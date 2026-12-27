package feature_test

import (
	"net/url"
	"slices"
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/internal/tenancy"
	"app/modules/payments"
)

func TestAdminManagesPaymentCredentialsAndProducts(t *testing.T) {
	t.Parallel()
	registerFakePay()
	client, admin := seeded(t, "admin@example.com")

	client.ActingAs(&admin).Get("/admin/payments/credentials").
		AssertOK().
		AssertInertia("admin/payments/Credentials")

	client.ActingAs(&admin).PostJSON("/admin/payments/credentials", map[string]any{
		"name":     "Fake USDT",
		"provider": fakePayProvider,
		"currency": "USDT-TRC20",
		"fields": map[string]string{
			"merchant_sn": "M-TEST",
			"api_secret":  "secret",
			"gateway":     "https://pay.test",
		},
		"status": "active",
	}).AssertRedirect("/admin/payments/credentials")

	client.ActingAs(&admin).PostJSON("/admin/payments/credentials", map[string]any{
		"name": "No secret", "provider": fakePayProvider, "currency": "USDT-TRC20",
		"fields": map[string]string{"merchant_sn": "M-TEST", "gateway": "https://pay.test"},
	}).AssertInvalid("fields.api_secret")
	client.ActingAs(&admin).PostJSON("/admin/payments/credentials", map[string]any{
		"name": "Private gateway", "provider": fakePayProvider, "currency": "USDT-TRC20",
		"fields": map[string]string{"merchant_sn": "M-TEST", "api_secret": "secret", "gateway": "http://169.254.169.254/"},
	}).AssertInvalid("fields.gateway")

	client.AssertDatabaseHas("payment_credentials", db.Values{
		"name": "Fake USDT", "provider": fakePayProvider, "currency": "USDT-TRC20", "status": "active",
	})

	cred, err := model.Query[payments.Credential]().Where("name", "=", "Fake USDT").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&admin).Get("/admin/payments/products").
		AssertOK().
		AssertInertia("admin/payments/Products")

	form := url.Values{
		"name":          {"USDT collect"},
		"provider":      {fakePayProvider},
		"credential_id": {strconv.FormatInt(cred.ID, 10)},
		"direction":     {"collect"},
		"currency":      {"USDT-TRC20"},
		"pay_method":    {"QR"},
		"scope_use":     {"collect"},
		"amount_scale":  {"10000"},
		"min_amount":    {"5"},
		"max_amount":    {"50"},
		"status":        {"active"},
	}
	as := client.ActingAs(&admin)
	as.Post("/admin/payments/products", form).AssertRedirect("/admin/payments/products")
	as.Get("/admin/payments/products?currency=USDT-TRC20").AssertOK().
		AssertProp("products.0.min_amount", 5).AssertProp("products.0.max_amount", 50)

	product, err := model.Query[payments.Product]().Where("name", "=", "USDT collect").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	path := "/admin/payments/products/" + strconv.FormatInt(product.ID, 10)
	form.Set("max_amount", "4")
	as.Put(path, form).AssertInvalid("max_amount")
	form.Set("max_amount", "-1")
	form.Set("min_amount", "-1")
	as.Put(path, form).AssertInvalid("min_amount", "max_amount")
	client.AssertDatabaseHas("payment_products", db.Values{"id": product.ID, "min_amount": 5, "max_amount": 50})

	form.Set("min_amount", "10")
	form.Set("max_amount", "0")
	as.Put(path, form).AssertRedirect("/admin/payments/products")
	client.AssertDatabaseHas("payment_products", db.Values{"id": product.ID, "min_amount": 10, "max_amount": 0})
}

func TestPaymentProductsFilter(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	cred, _ := seedLocalCollectProduct(t, client)
	prefix := "FilterProbe-" + strconv.FormatInt(cred.ID, 10)
	active := payments.Product{
		Name: prefix + "-active", Provider: fakePayProvider, CredentialID: cred.ID,
		Direction: payments.DirectionCollect, Currency: "VND", PayMethod: "QR",
		ScopeUse: payments.ScopeBoth, AmountScale: 10000, Status: payments.ProductActive,
	}
	disabled := payments.Product{
		Name: prefix + "-disabled", Provider: fakePayProvider, CredentialID: cred.ID,
		Direction: payments.DirectionCollect, Currency: "VND", PayMethod: "QR",
		ScopeUse: payments.ScopeCollect, AmountScale: 10000, Status: payments.ProductDisabled,
	}
	for _, p := range []*payments.Product{&active, &disabled} {
		if err := model.Create(client.Context(), p); err != nil {
			t.Fatal(err)
		}
	}

	as := client.ActingAs(&admin)
	as.Get("/admin/payments/products?q=" + prefix).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("products", 2).Equals("q", prefix)
	})
	as.Get("/admin/payments/products?q=" + prefix + "&status=active").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("products", 1).First("products", func(row *webtest.JSON) {
			row.Equals("name", active.Name).Equals("status", "active").Etc()
		}).Equals("status", "active")
	})
	as.Get("/admin/payments/products?q=" + prefix + "&scope_use=collect").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("products", 1).First("products", func(row *webtest.JSON) {
			row.Equals("name", disabled.Name).Etc()
		}).Equals("scope_use", "collect")
	})
	as.Get("/admin/payments/products?q=" + prefix + "&direction=payout").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("products", 0)
	})
}

func TestTenantCollectMethodsAndPublicMethods(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	_, product := seedLocalCollectProduct(t, client)

	client.ActingAs(&admin).Get("/admin/payments/collect-methods").
		AssertOK().
		AssertInertia("admin/payments/CollectMethods")

	client.ActingAs(&admin).PutJSON("/admin/payments/collect-methods", map[string]any{
		"items": []map[string]any{{
			"source": "local", "source_id": product.ID, "name": "Top up QR", "enabled": true,
		}},
	}).AssertRedirect("/admin/payments/collect-methods")

	client.AssertDatabaseHas("collect_methods", db.Values{
		"source": "local", "source_id": product.ID, "enabled": true, "name": "Top up QR",
	})

	if err := model.Update(client.Context(), &product, db.Values{"min_amount": 10, "max_amount": 30}); err != nil {
		t.Fatal(err)
	}
	body := client.GetJSON("/api/public/v1/payments/methods").AssertOK().JSON[map[string]any]()
	methods, _ := body["methods"].([]any)
	found := false
	for _, raw := range methods {
		m := raw.(map[string]any)
		if m["name"] == "Top up QR" && m["direction"] == "collect" && m["source"] == "local" {
			if m["min_amount"] != float64(10) || m["max_amount"] != float64(30) {
				t.Fatalf("collect method did not inherit product limits: %#v", m)
			}
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("missing Top up QR in %#v", body)
	}

	client.Get("/pay").AssertOK().AssertInertia("public/Pay").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Each("methods", func(item *webtest.JSON) {
			item.Where("direction", func(direction string) bool {
				return direction == "collect"
			})
			item.Etc()
		})
		props.Etc()
	})
	client.PostJSON("/api/public/v1/payments/collect", map[string]any{
		"source": "local", "source_id": product.ID, "amount": 9, "user_id": "below-min",
	}).AssertInvalid("amount")
	client.AssertDatabaseMissing("payments", db.Values{"source_id": "below-min"})
}

func TestCheckoutEnforcesProductLimitsBeforeScaling(t *testing.T) {
	t.Parallel()
	registerFakePay()
	client, _ := seeded(t, "admin@example.com")
	product := enableFakePayCollectMethod(t, client)
	ctx := client.Context()
	if err := model.Update(ctx, &product, db.Values{"min_amount": 5, "max_amount": 10}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := payments.CollectWithProduct(ctx, product.ID, payments.CreateInput{Amount: 4, IdempotencyKey: "low-collect"}); err == nil {
		t.Fatal("expected below-minimum collect to fail")
	}
	client.AssertDatabaseMissing("payments", db.Values{"idempotency_key": "low-collect"})
	client.PostJSON("/api/public/v1/payments/collect", map[string]any{
		"source": "local", "source_id": product.ID, "amount": 10, "user_id": "at-max",
	}).AssertOK()
	client.AssertDatabaseHas("payments", db.Values{"source_id": "at-max", "amount": 1000})
	client.PostJSON("/api/public/v1/orders", map[string]any{
		"source": "local", "source_id": product.ID, "amount": 11, "product": map[string]string{"name": "Above limit"},
	}).AssertInvalid("amount")

	if err := model.Update(ctx, &product, db.Values{"direction": payments.DirectionPayout}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := payments.PayoutWithProduct(ctx, product.ID, payments.PayoutInput{Amount: 11, IdempotencyKey: "high-payout"}); err == nil || err.Error() != "Amount must be between 5 and 10." {
		t.Fatalf("expected above-maximum payout to fail validation, got %v", err)
	}
	client.AssertDatabaseMissing("payouts", db.Values{"idempotency_key": "high-payout"})
}

func TestCredentialsAndProductsInUseCannotBeDeleted(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	cred, product := seedLocalCollectProduct(t, client)
	unused := product
	unused.ID, unused.Name = 0, "Never used"
	create(t, ctx, &unused)
	if _, _, err := payments.CollectWithProduct(ctx, product.ID, payments.CreateInput{Amount: 10, IdempotencyKey: "keeps-product"}); err != nil {
		t.Fatal(err)
	}

	as := client.ActingAs(&admin)
	products, credentials := "/admin/payments/products", "/admin/payments/credentials"
	as.Delete(products+"/"+strconv.FormatInt(product.ID, 10)).AssertRedirect(products).
		AssertFlash("error", "This product has payments or payouts and can't be deleted. Disable it instead.")
	as.Delete(products+"/"+strconv.FormatInt(unused.ID, 10)).AssertRedirect(products).AssertFlash("status", "Product deleted.")
	as.Delete(credentials+"/"+strconv.FormatInt(cred.ID, 10)).AssertRedirect(credentials).
		AssertFlash("error", "This credential has payment products and can't be deleted.")

	client.AssertDatabaseHas("payment_products", db.Values{"id": product.ID})
	client.AssertDatabaseMissing("payment_products", db.Values{"id": unused.ID})
	client.AssertDatabaseHas("payment_credentials", db.Values{"id": cred.ID})
}

func TestAPlatformProductATenantPaidWithCannotBeDeleted(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	_, product := seedLocalCollectProduct(t, client)
	acme := provisionAcme(t, client)
	as := client.ActingAs(&admin)
	grants := "/platform/payments/tenants/" + strconv.FormatInt(acme.ID, 10) + "/products"
	as.PutJSON(platformURL+grants, map[string]any{"product_ids": []int64{product.ID, 9999}}).AssertRedirect(grants)
	client.AssertDatabaseCount("tenant_payment_products", 1)

	tenantCtx, err := tenancy.Enter(client.Context(), acme)
	if err != nil {
		t.Fatal(err)
	}
	in := payments.CreateInput{
		Provider: product.Provider, Source: "order", SourceID: "1", Amount: 10, Currency: "VND", IdempotencyKey: "tenant-paid",
		Metadata: map[string]string{"product_id": strconv.FormatInt(product.ID, 10), "product_source": payments.CollectSourcePlatform},
	}
	if _, _, err := payments.Create(tenantCtx, in); err != nil {
		t.Fatal(err)
	}

	as.Delete(platformURL+"/platform/payments/products/"+strconv.FormatInt(product.ID, 10)).
		AssertFlash("error", "This product has payments or payouts and can't be deleted. Disable it instead.")
	client.AssertDatabaseHas("payment_products", db.Values{"id": product.ID})
}

func TestPlatformGrantsTenantProducts(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	_, product := seedLocalCollectProduct(t, client)
	acme := provisionAcme(t, client)

	path := "/platform/payments/tenants/" + strconv.FormatInt(acme.ID, 10) + "/products"
	client.ActingAs(&admin).Get(platformURL + path).
		AssertOK().
		AssertInertia("platform/payments/TenantGrants")

	client.ActingAs(&admin).PutJSON(platformURL+path, map[string]any{
		"product_ids": []int64{product.ID},
	}).AssertRedirect(path)

	client.AssertDatabaseHas("tenant_payment_products", db.Values{
		"tenant_id": acme.ID, "payment_product_id": product.ID, "enabled": true,
	})
}

func TestBanksPage(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	client.ActingAs(&admin).Get(platformURL + "/platform/payments/banks").
		AssertOK().
		AssertInertia("admin/payments/Banks")
	client.ActingAs(&admin).Get("/admin/payments/banks").AssertNotFound()
}

func TestProductRejectsCredentialProviderMismatch(t *testing.T) {
	t.Parallel()
	registerFakePay()
	client, admin := seeded(t, "admin@example.com")
	sealed, err := payments.SealConfig(client.Context(), payments.CredentialConfig{
		"merchant_sn": "M-FAKE", "api_secret": "sekrit", "gateway": "https://pay.test",
	})
	if err != nil {
		t.Fatal(err)
	}
	cred := payments.Credential{
		Name: "Fake only", Provider: fakePayProvider, Currency: "VND",
		Config: sealed, Status: payments.CredentialActive,
	}
	if err := model.Create(client.Context(), &cred); err != nil {
		t.Fatal(err)
	}

	before, err := model.Query[payments.Product]().Count(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&admin).Post("/admin/payments/products", url.Values{
		"name":          {"Bad"},
		"provider":      {"stripe"},
		"credential_id": {strconv.FormatInt(cred.ID, 10)},
		"direction":     {"collect"},
		"currency":      {"VND"},
		"status":        {"active"},
	})
	after, err := model.Query[payments.Product]().Count(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Fatalf("mismatched product was created (%d → %d)", before, after)
	}
}

func seedLocalCollectProduct(t *testing.T, client *laraveltest.Client) (payments.Credential, payments.Product) {
	t.Helper()
	registerFakePay()
	sealed, err := payments.SealConfig(client.Context(), payments.CredentialConfig{
		"merchant_sn": "M-FAKE", "api_secret": "sekrit", "gateway": "https://pay.test",
	})
	if err != nil {
		t.Fatal(err)
	}
	cred := payments.Credential{
		Name: "Fake fake", Provider: fakePayProvider, Currency: "VND",
		Config: sealed, Status: payments.CredentialActive,
	}
	if err := model.Create(client.Context(), &cred); err != nil {
		t.Fatal(err)
	}
	product := payments.Product{
		Name: "QR", Provider: fakePayProvider, CredentialID: cred.ID,
		Direction: payments.DirectionCollect, Currency: "VND", PayMethod: "QR",
		ScopeUse: payments.ScopeBoth, AmountScale: 10000, Status: payments.ProductActive,
	}
	if err := model.Create(client.Context(), &product); err != nil {
		t.Fatal(err)
	}
	return cred, product
}

func TestDisabledProductOrCredentialStopsNewPaymentsOnly(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	product := enableFakePayCollectMethod(t, client)
	ctx := client.Context()
	collect := map[string]any{"source": "local", "source_id": product.ID, "amount": 10, "user_id": "in-flight"}
	client.PostJSON("/api/public/v1/payments/collect", collect).AssertOK()
	inFlight, err := model.Query[payments.Payment]().Where("source_id", "=", "in-flight").First(ctx)
	if err != nil {
		t.Fatal(err)
	}

	offered := func() bool {
		t.Helper()
		client.Get("/pay").AssertOK()
		body := client.GetJSON("/api/public/v1/payments/methods").AssertOK().JSON[map[string]any]()
		methods, _ := body["methods"].([]any)
		return slices.ContainsFunc(methods, func(m any) bool {
			return m.(map[string]any)["source_id"] == float64(product.ID)
		})
	}
	if !offered() {
		t.Fatal("an active product should be offered")
	}
	unavailable := func() {
		t.Helper()
		if offered() {
			t.Fatal("a disabled product is still offered")
		}
		client.PostJSON("/api/public/v1/payments/collect", collect).AssertInvalid("source_id")
		client.PostJSON("/api/public/v1/orders", collect).AssertInvalid("source_id")
	}
	if err := model.Update(ctx, &product, db.Values{"status": payments.ProductDisabled}); err != nil {
		t.Fatal(err)
	}
	settles := func() {
		t.Helper()
		params, err := payments.CredentialParamsForPaymentID(ctx, inFlight.ID, fakePayProvider)
		if err != nil || params == nil {
			t.Fatalf("params of a payment already started = %v, %v", params, err)
		}
	}
	unavailable()
	settles()

	if err := model.Update(ctx, &product, db.Values{"status": payments.ProductActive}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table("payment_credentials").WhereEq("id", product.CredentialID).
		Update(ctx, db.Values{"status": payments.CredentialDisabled}); err != nil {
		t.Fatal(err)
	}
	unavailable()
	settles()

	collect["source_id"] = product.ID + 1000
	client.PostJSON("/api/public/v1/payments/collect", collect).AssertInvalid("source_id")
}

func TestVisitorCannotSetTheChannelFee(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	product := enableFakePayCollectMethod(t, client)
	client.PostJSON("/api/public/v1/payments/collect", map[string]any{
		"source": "local", "source_id": product.ID, "amount": 10, "user_id": "fee-payer",
		"metadata": map[string]string{"fee": "99999999"},
	}).AssertOK()
	payment, err := model.Query[payments.Payment]().Where("source_id", "=", "fee-payer").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	client.Post("/payments/fakepay/notify", url.Values{
		"payment_id": {strconv.FormatInt(payment.ID, 10)}, "status": {payments.StatusPaid},
	}).AssertOK()
	client.AssertDatabaseHas("wallet_accounts", db.Values{"currency": "VND", "balance": 1000})
}

func TestProductsOfAChannelNoLongerInstalledAreNotOffered(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	product := enableFakePayCollectMethod(t, client)
	methods := func() int {
		t.Helper()
		body := client.GetJSON("/api/public/v1/payments/methods").AssertOK().JSON[map[string]any]()
		return len(body["methods"].([]any))
	}
	before := methods()
	if err := model.Update(client.Context(), &product, db.Values{"provider": "removed"}); err != nil {
		t.Fatal(err)
	}
	if after := methods(); after != before-1 {
		t.Fatalf("%d methods offered, want %d", after, before-1)
	}
	client.PostJSON("/api/public/v1/payments/collect", map[string]any{
		"source": "local", "source_id": product.ID, "amount": 10, "user_id": "u1",
	}).AssertUnprocessable()
}

func TestCredentialFieldsLeftBlankAreOptionalOrKept(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	fields := map[string]any{"app_id": "app-1", "private_key": "key-1", "platform_public_key": "pub-1", "gateway": "", "seller_id": ""}
	body := map[string]any{"name": "Blank gateway", "provider": "alipay", "currency": "", "status": "active", "fields": fields}
	as.PostJSON("/admin/payments/credentials", body).AssertRedirect("/admin/payments/credentials")

	cred, err := model.Query[payments.Credential]().Where("name", "=", "Blank gateway").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	fields["app_id"], fields["private_key"] = "app-2", ""
	as.PutJSON("/admin/payments/credentials/"+strconv.FormatInt(cred.ID, 10), body).AssertRedirect("/admin/payments/credentials")
	if cred, err = model.Find[payments.Credential](client.Context(), cred.ID); err != nil {
		t.Fatal(err)
	}
	cfg, err := payments.OpenConfig(client.Context(), cred.Config)
	if err != nil {
		t.Fatal(err)
	}
	if cfg["app_id"] != "app-2" || cfg["private_key"] != "key-1" {
		t.Fatalf("app_id = %q, private_key = %q", cfg["app_id"], cfg["private_key"])
	}

	fields["app_id"] = ""
	as.PutJSON("/admin/payments/credentials/"+strconv.FormatInt(cred.ID, 10), body).AssertInvalid("fields.app_id")
}
