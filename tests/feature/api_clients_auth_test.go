package feature_test

import (
	"strconv"
	"testing"

	"go.laravel.com/db"
)

func TestAPIClientKeyAuthenticatesWithScopes(t *testing.T) {
	client, _ := seeded(t, "admin@example.com")
	issued := client.PostJSON("/api/v1/tokens", map[string]string{
		"email": "admin@example.com", "password": "Admin123",
	}).AssertOK()
	userToken := issued.JSON[struct {
		Token string `json:"token"`
	}]().Token
	api := client.WithToken(userToken)

	created := api.PostJSON("/api/v1/clients", map[string]string{
		"name": "reader", "scopes": "articles:read",
	}).AssertCreated()
	key := created.JSON[struct {
		Key string `json:"key"`
	}]().Key
	if key == "" || key[:3] != "ck_" {
		t.Fatalf("unexpected key %q", key)
	}

	client.WithToken(key).GetJSON("/api/v1/articles").AssertOK()
	client.WithToken(key).PostJSON("/api/v1/articles", map[string]any{
		"title": "Nope", "slug": "nope", "body": "x",
	}).AssertForbidden()

	api.GetJSON("/api/v1/clients").AssertOK()
	client.AssertDatabaseHas("api_clients", db.Values{"name": "reader"})

	api.PostJSON("/api/v1/clients", map[string]string{"name": "typo", "scopes": "articles:read,articles.view"}).
		AssertInvalid("scopes")
}

func TestAPIClientCanBeRevoked(t *testing.T) {
	client, _ := seeded(t, "admin@example.com")
	issued := client.PostJSON("/api/v1/tokens", map[string]string{
		"email": "admin@example.com", "password": "Admin123",
	}).AssertOK()
	api := client.WithToken(issued.JSON[struct {
		Token string `json:"token"`
	}]().Token)

	created := api.PostJSON("/api/v1/clients", map[string]string{"name": "temp", "scopes": "*"}).AssertCreated()
	body := created.JSON[struct {
		ID  int64  `json:"id"`
		Key string `json:"key"`
	}]()

	api.DeleteJSON("/api/v1/clients/" + strconv.FormatInt(body.ID, 10)).AssertNoContent()
	client.WithToken(body.Key).GetJSON("/api/v1/me").AssertUnauthorized()
}

func TestNonAdminCannotMintAnUnrestrictedServiceKey(t *testing.T) {
	client, _ := seeded(t, "admin@example.com")
	userWith(t, client, "integrator@example.com", "api.manage", "articles.view")
	api := apiToken(t, client, "integrator@example.com", "Password123")

	api.PostJSON("/api/v1/clients", map[string]any{"name": "god", "scopes": "*", "service": true}).
		AssertInvalid("scopes")
	api.PostJSON("/api/v1/clients", map[string]any{"name": "users", "scopes": "users:write", "service": true}).
		AssertInvalid("scopes")
	api.PostJSON("/api/v1/clients", map[string]any{"name": "reader", "scopes": "articles:read", "service": true}).
		AssertCreated()
}

func TestNonAdminCannotRotateAnotherUsersKey(t *testing.T) {
	client, _ := seeded(t, "admin@example.com")
	admin := apiToken(t, client, "admin@example.com", "Admin123")
	adminKey := admin.PostJSON("/api/v1/clients", map[string]any{"name": "ops", "scopes": "*", "service": true}).
		AssertCreated().JSON[struct {
		ID int64 `json:"id"`
	}]()

	integrator := userWith(t, client, "integrator@example.com", "api.manage")
	client.ActingAs(&integrator).
		Post("/api-clients/"+strconv.FormatInt(adminKey.ID, 10)+"/rotate", nil).
		AssertForbidden()
}

func TestServiceKeyCannotListPersonalTokens(t *testing.T) {
	client, _ := seeded(t, "admin@example.com")
	admin := apiToken(t, client, "admin@example.com", "Admin123")
	key := admin.PostJSON("/api/v1/clients", map[string]any{"name": "ops", "scopes": "*", "service": true}).
		AssertCreated().JSON[struct {
		Key string `json:"key"`
	}]().Key

	client.NewBrowser().WithToken(key).GetJSON("/api/v1/tokens").AssertForbidden()
}
