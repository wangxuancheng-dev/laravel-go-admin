package feature_test

import (
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

func TestAPIIssuesAndAcceptsABearerToken(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")

	client.GetJSON("/api/v1/me").AssertUnauthorized()

	client.PostJSON("/api/v1/tokens", map[string]string{
		"email":    "admin@example.com",
		"password": "wrong-password",
	}).AssertInvalid("email")

	issued := client.PostJSON("/api/v1/tokens", map[string]string{
		"email":    "admin@example.com",
		"password": "Admin123",
		"name":     "phone",
	}).AssertOK()

	body := issued.JSON[struct {
		Token     string `json:"token"`
		TokenType string `json:"token_type"`
		Name      string `json:"name"`
	}]()
	if body.Token == "" || body.TokenType != "Bearer" || body.Name != "phone" {
		t.Fatalf("unexpected token response: %+v", body)
	}

	client.AssertDatabaseHas("personal_access_tokens", db.Values{"name": "phone"})

	client.WithToken(body.Token).
		GetJSON("/api/v1/me").
		AssertOK().
		AssertJSON(map[string]any{
			"email": "admin@example.com",
			"name":  "Admin",
		})
}

func TestAPITokenIssueRefusesDisabledUsers(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	demo, err := model.Query[models.User]().Where("email", "=", "demo@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&admin).Post("/admin/users/"+strconv.FormatInt(demo.ID, 10)+"/disable", url.Values{}).
		AssertRedirect("/admin/users/" + strconv.FormatInt(demo.ID, 10) + "/edit")

	client.PostJSON("/api/v1/tokens", map[string]string{
		"email":    "demo@example.com",
		"password": "Demo1234",
	}).AssertInvalid("email")
}

func TestAPIRevokesTheCurrentBearerToken(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")

	issued := client.PostJSON("/api/v1/tokens", map[string]string{
		"email":    "admin@example.com",
		"password": "Admin123",
	}).AssertOK()

	token := issued.JSON[struct {
		Token string `json:"token"`
	}]().Token
	api := client.WithToken(token)

	api.DeleteJSON("/api/v1/tokens/current").AssertOK().AssertJSON(map[string]string{"status": "revoked"})
	api.GetJSON("/api/v1/me").AssertUnauthorized()
	client.AssertDatabaseCount("personal_access_tokens", 0)
}
