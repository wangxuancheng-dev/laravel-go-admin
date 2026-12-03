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
		"name": "reader", "scopes": "articles.view",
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
