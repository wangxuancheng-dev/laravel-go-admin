package feature_test

import (
	"strconv"
	"testing"

	"go.laravel.com/db"
)

func TestAPIClientKeyAuthenticatesWithScopes(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	admin := apiToken(t, client, "admin@example.com", "Admin123")
	adminKey := admin.PostJSON("/api/v1/clients", map[string]any{"name": "ops", "scopes": "*", "service": true}).
		AssertCreated().JSON[struct {
		ID int64 `json:"id"`
	}]()

	integrator := userWith(t, client, "integrator@example.com", "api.manage")
	client.ActingAs(&integrator).
		Post("/admin/api-clients/"+strconv.FormatInt(adminKey.ID, 10)+"/rotate", nil).
		AssertForbidden()
}

func TestServiceKeyCannotListPersonalTokens(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	admin := apiToken(t, client, "admin@example.com", "Admin123")
	key := admin.PostJSON("/api/v1/clients", map[string]any{"name": "ops", "scopes": "*", "service": true}).
		AssertCreated().JSON[struct {
		Key string `json:"key"`
	}]().Key

	client.NewBrowser().WithToken(key).GetJSON("/api/v1/tokens").AssertForbidden()
}

func TestAPIClientKeyOnlyWorksFromAllowedIPs(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	api := apiToken(t, client, "admin@example.com", "Admin123")

	api.PostJSON("/api/v1/clients", map[string]string{"name": "bad", "allowed_ips": "203.0.113.0/24,not-an-ip"}).
		AssertInvalid("allowed_ips")
	created := api.PostJSON("/api/v1/clients", map[string]string{
		"name": "payments", "scopes": "*", "allowed_ips": " 203.0.113.0/24 , 203.0.113.0/24",
	}).AssertCreated().JSON[struct {
		ID  int64  `json:"id"`
		Key string `json:"key"`
	}]()
	client.AssertDatabaseHas("api_clients", db.Values{"id": created.ID, "allowed_ips": "203.0.113.0/24"})

	client.WithIP("203.0.113.5").WithToken(created.Key).GetJSON("/api/v1/me").AssertOK()

	outsider := client.WithIP("198.51.100.7").WithToken(created.Key)
	outsider.GetJSON("/api/v1/me").AssertForbidden()
	outsider.GetJSON("/api/v1/articles").AssertForbidden()
	client.AssertDatabaseHas("security_logs", db.Values{"event": "api_client.ip_denied", "ip": "198.51.100.7"})
	denials, err := db.Table("security_logs").WhereEq("event", "api_client.ip_denied").Count(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if denials != 1 {
		t.Fatalf("repeat refusals within a minute should log once, got %d rows", denials)
	}

	listed := api.GetJSON("/api/v1/clients").AssertOK().JSON[struct {
		Data []struct {
			ID         int64 `json:"id"`
			LastDenied *struct {
				IP string `json:"ip"`
			} `json:"last_denied"`
		} `json:"data"`
	}]()
	var seen string
	for _, c := range listed.Data {
		if c.ID == created.ID && c.LastDenied != nil {
			seen = c.LastDenied.IP
		}
	}
	if seen != "198.51.100.7" {
		t.Fatalf("client list should show the refused address, got %q", seen)
	}

	path := "/api/v1/clients/" + strconv.FormatInt(created.ID, 10)
	api.PutJSON(path, map[string]string{"allowed_ips": "203.0.113.0/24,198.51.100.7"}).AssertOK()
	outsider.GetJSON("/api/v1/me").AssertOK()

	api.PutJSON(path, map[string]string{"allowed_ips": ""}).AssertOK()
	client.WithIP("192.0.2.44").WithToken(created.Key).GetJSON("/api/v1/me").AssertOK()
}

func TestAPIClientIPsFollowRotatePermission(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	admin := apiToken(t, client, "admin@example.com", "Admin123")
	userWith(t, client, "integrator@example.com", "api.manage")
	integrator := apiToken(t, client, "integrator@example.com", "Password123")

	id := admin.PostJSON("/api/v1/clients", map[string]string{"name": "admin's"}).AssertCreated().JSON[struct {
		ID int64 `json:"id"`
	}]().ID
	integrator.PutJSON("/api/v1/clients/"+strconv.FormatInt(id, 10), map[string]string{"allowed_ips": "0.0.0.0/0"}).
		AssertForbidden()
}
