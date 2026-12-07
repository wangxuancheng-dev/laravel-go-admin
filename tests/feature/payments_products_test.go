package feature_test

import (
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/modules/payments"
)

func TestAdminManagesPaymentCredentialsAndProducts(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")

	client.ActingAs(&admin).Get("/payments/credentials").
		AssertOK().
		AssertInertia("admin/payments/Credentials")

	client.ActingAs(&admin).PostJSON("/payments/credentials", map[string]any{
		"name":     "Ocean VN",
		"provider": "ocean",
		"currency": "VND",
		"fields": map[string]string{
			"merchant_sn": "M-TEST",
			"api_secret":  "secret",
			"gateway":     "https://ocean.test",
		},
		"status": "active",
	}).AssertRedirect("/payments/credentials")

	client.AssertDatabaseHas("payment_credentials", db.Values{
		"name": "Ocean VN", "provider": "ocean", "currency": "VND", "status": "active",
	})

	cred, err := model.Query[payments.Credential]().Where("name", "=", "Ocean VN").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&admin).Get("/payments/products").
		AssertOK().
		AssertInertia("admin/payments/Products")

	client.ActingAs(&admin).Post("/payments/products", url.Values{
		"name":          {"VN QR collect"},
		"provider":      {"ocean"},
		"credential_id": {strconv.FormatInt(cred.ID, 10)},
		"direction":     {"collect"},
		"currency":      {"VND"},
		"pay_method":    {"QR"},
		"scope_use":     {"storefront"},
		"amount_scale":  {"10000"},
		"status":        {"active"},
	}).AssertRedirect("/payments/products")

	client.AssertDatabaseHas("payment_products", db.Values{
		"name": "VN QR collect", "direction": "collect", "provider": "ocean",
	})
}

func TestPaymentProductsFilter(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	cred, _ := seedLocalCollectProduct(t, client)
	prefix := "FilterProbe-" + strconv.FormatInt(cred.ID, 10)
	active := payments.Product{
		Name: prefix + "-active", Provider: "ocean", CredentialID: cred.ID,
		Direction: payments.DirectionCollect, Currency: "VND", PayMethod: "QR",
		ScopeUse: payments.ScopeBoth, AmountScale: 10000, Status: payments.ProductActive,
	}
	disabled := payments.Product{
		Name: prefix + "-disabled", Provider: "ocean", CredentialID: cred.ID,
		Direction: payments.DirectionCollect, Currency: "VND", PayMethod: "QR",
		ScopeUse: payments.ScopeStorefront, AmountScale: 10000, Status: payments.ProductDisabled,
	}
	for _, p := range []*payments.Product{&active, &disabled} {
		if err := model.Create(client.Context(), p); err != nil {
			t.Fatal(err)
		}
	}

	as := client.ActingAs(&admin)
	as.Get("/payments/products?q=" + prefix).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("products", 2).Equals("q", prefix)
	})
	as.Get("/payments/products?q=" + prefix + "&status=active").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("products", 1).First("products", func(row *webtest.JSON) {
			row.Equals("name", active.Name).Equals("status", "active").Etc()
		}).Equals("status", "active")
	})
	as.Get("/payments/products?q=" + prefix + "&scope_use=storefront").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("products", 1).First("products", func(row *webtest.JSON) {
			row.Equals("name", disabled.Name).Etc()
		}).Equals("scope_use", "storefront")
	})
	as.Get("/payments/products?q=" + prefix + "&direction=payout").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("products", 0)
	})
}

func TestTenantOfferingsAndPublicMethods(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	cred, product := seedLocalCollectProduct(t, client)

	client.ActingAs(&admin).Get("/payments/offerings").
		AssertOK().
		AssertInertia("admin/payments/Offerings")

	client.ActingAs(&admin).PutJSON("/payments/offerings", map[string]any{
		"items": []map[string]any{{
			"source": "local", "source_id": product.ID, "name": "Top up QR", "enabled": true,
		}},
	}).AssertRedirect("/payments/offerings")

	client.AssertDatabaseHas("payment_offerings", db.Values{
		"source": "local", "source_id": product.ID, "enabled": true, "name": "Top up QR",
	})

	body := client.GetJSON("/api/public/v1/payments/methods").AssertOK().JSON[map[string]any]()
	methods, _ := body["methods"].([]any)
	found := false
	for _, raw := range methods {
		m := raw.(map[string]any)
		if m["name"] == "Top up QR" && m["direction"] == "collect" && m["source"] == "local" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("missing Top up QR in %#v", body)
	}

	client.Get("/pay").AssertOK().AssertInertia("public/Pay")
	_ = cred
}

func TestPlatformGrantsTenantProducts(t *testing.T) {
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
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	client.ActingAs(&admin).Get(platformURL + "/platform/payments/banks").
		AssertOK().
		AssertInertia("admin/payments/Banks")
	client.ActingAs(&admin).Get("/payments/banks").AssertNotFound()
}

func TestProductRejectsCredentialProviderMismatch(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	sealed, err := payments.SealConfig(client.Context(), payments.CredentialConfig{
		"merchant_sn": "M-FAKE", "api_secret": "sekrit", "gateway": "https://ocean.test",
	})
	if err != nil {
		t.Fatal(err)
	}
	cred := payments.Credential{
		Name: "Ocean only", Provider: "ocean", Currency: "VND",
		Config: sealed, Status: payments.CredentialActive,
	}
	if err := model.Create(client.Context(), &cred); err != nil {
		t.Fatal(err)
	}

	before, err := model.Query[payments.Product]().Count(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&admin).Post("/payments/products", url.Values{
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
	sealed, err := payments.SealConfig(client.Context(), payments.CredentialConfig{
		"merchant_sn": "M-FAKE", "api_secret": "sekrit", "gateway": "https://ocean.test",
	})
	if err != nil {
		t.Fatal(err)
	}
	cred := payments.Credential{
		Name: "Ocean fake", Provider: "ocean", Currency: "VND",
		Config: sealed, Status: payments.CredentialActive,
	}
	if err := model.Create(client.Context(), &cred); err != nil {
		t.Fatal(err)
	}
	product := payments.Product{
		Name: "QR", Provider: "ocean", CredentialID: cred.ID,
		Direction: payments.DirectionCollect, Currency: "VND", PayMethod: "QR",
		ScopeUse: payments.ScopeBoth, AmountScale: 10000, Status: payments.ProductActive,
	}
	if err := model.Create(client.Context(), &product); err != nil {
		t.Fatal(err)
	}
	return cred, product
}
