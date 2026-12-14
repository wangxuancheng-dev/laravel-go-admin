package feature_test

import (
	"strconv"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

func TestAPIListsUsersAndArticles(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	issued := client.PostJSON("/api/v1/tokens", map[string]string{
		"email": "admin@example.com", "password": "Admin123", "name": "cli",
	}).AssertOK()
	token := issued.JSON[struct {
		Token string `json:"token"`
	}]().Token
	api := client.WithToken(token)

	api.GetJSON("/api/v1/users").AssertOK()
	api.GetJSON("/api/v1/articles").AssertOK()

	created := api.PostJSON("/api/v1/articles", map[string]any{
		"title": "API Post", "slug": "api-post", "body": "from api", "published": true,
	}).AssertCreated()
	id := created.JSON[struct {
		ID int64 `json:"id"`
	}]().ID

	api.GetJSON("/api/v1/articles/" + strconv.FormatInt(id, 10)).AssertOK()
	api.DeleteJSON("/api/v1/articles/" + strconv.FormatInt(id, 10)).AssertNoContent()
}

func TestAPIListsAndRevokesNamedTokens(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")

	first := client.PostJSON("/api/v1/tokens", map[string]any{
		"email": "admin@example.com", "password": "Admin123", "name": "phone", "expires_in": 3600,
	}).AssertOK()
	phone := first.JSON[struct {
		Token string `json:"token"`
	}]().Token

	second := client.PostJSON("/api/v1/tokens", map[string]string{
		"email": "admin@example.com", "password": "Admin123", "name": "laptop",
	}).AssertOK()
	laptop := second.JSON[struct {
		Token string `json:"token"`
	}]().Token

	listed := client.WithToken(laptop).GetJSON("/api/v1/tokens").AssertOK()
	data := listed.JSON[struct {
		Data []struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		} `json:"data"`
	}]().Data
	if len(data) < 2 {
		t.Fatalf("expected at least 2 tokens, got %d", len(data))
	}

	var phoneID int64
	for _, tok := range data {
		if tok.Name == "phone" {
			phoneID = tok.ID
		}
	}
	if phoneID == 0 {
		t.Fatal("phone token missing from list")
	}

	client.WithToken(laptop).
		DeleteJSON("/api/v1/tokens/" + strconv.FormatInt(phoneID, 10)).
		AssertNoContent()
	client.WithToken(phone).GetJSON("/api/v1/me").AssertUnauthorized()
	client.WithToken(laptop).GetJSON("/api/v1/me").AssertOK()
}

func TestExpiredAPITokenIsRejected(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	issued := client.PostJSON("/api/v1/tokens", map[string]any{
		"email": "admin@example.com", "password": "Admin123", "name": "brief", "expires_in": 60,
	}).AssertOK()
	token := issued.JSON[struct {
		Token string `json:"token"`
	}]().Token

	row, err := model.Query[models.PersonalAccessToken]().Where("name", "=", "brief").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	past := date.Now(client.Context()).UTC().Add(-time.Minute)
	if err := model.Update(client.Context(), &row, db.Values{"expires_at": past}); err != nil {
		t.Fatal(err)
	}

	client.WithToken(token).GetJSON("/api/v1/me").AssertUnauthorized()
}

func TestAPIClientsCanBeIssued(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	issued := client.PostJSON("/api/v1/tokens", map[string]string{
		"email": "admin@example.com", "password": "Admin123",
	}).AssertOK()
	token := issued.JSON[struct {
		Token string `json:"token"`
	}]().Token
	api := client.WithToken(token)

	api.PostJSON("/api/v1/clients", map[string]string{
		"name": "billing", "scopes": "articles:read",
	}).AssertCreated()
	api.GetJSON("/api/v1/clients").AssertOK()
	client.AssertDatabaseHas("api_clients", db.Values{"name": "billing"})
}
