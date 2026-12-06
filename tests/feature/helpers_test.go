package feature_test

import (
	"strings"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/actions"
	"app/internal/features"
	"app/internal/quota"
	"app/models"
	"app/tests"
)

// seeded returns a client with the demo data seeded and the user with the given email.
func seeded(t *testing.T, email string, with ...laraveltest.Option) (*laraveltest.Client, models.User) {
	t.Helper()
	client := tests.New(t, with...)
	features.Invalidate(client.Context())
	quota.Invalidate(client.Context())
	client.Seed("database")

	user, err := model.Query[models.User]().Where("email", "=", email).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	return client, user
}

var tenancyOn = laraveltest.Env(map[string]string{
	"TENANCY_ENABLED":     "true",
	"PLATFORM_HOST":       "platform.test",
	"TENANCY_BASE_DOMAIN": "tenants.test",
	"APP_URL":             "http://platform.test",
})

// userWith creates a user whose only role grants the given permission slugs.
func userWith(t *testing.T, client *laraveltest.Client, email string, slugs ...string) models.User {
	t.Helper()
	ctx := client.Context()
	permissions, err := model.Query[models.Permission]().WhereIn("slug", slugs).Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, p := range permissions {
		ids = append(ids, p.ID)
	}
	slug := strings.NewReplacer("@", "-", ".", "-").Replace(email)
	role, err := actions.CreateRole(ctx, actions.RoleInput{Name: email, Slug: slug, PermissionIDs: ids})
	if err != nil {
		t.Fatal(err)
	}
	user, err := actions.CreateUser(ctx, actions.UserInput{
		Name: email, Email: email, Password: "Password123", RoleIDs: []int64{role.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	return user
}

// apiToken signs in through the API and returns a client carrying the token.
func apiToken(t *testing.T, client *laraveltest.Client, email, password string) *laraveltest.Client {
	t.Helper()
	return apiTokenAt(t, client, "/api/v1/tokens", email, password)
}

// apiTokenAt is apiToken against a full token URL, such as a tenant host's.
func apiTokenAt(t *testing.T, client *laraveltest.Client, tokenURL, email, password string) *laraveltest.Client {
	t.Helper()
	token := client.PostJSON(tokenURL, map[string]string{"email": email, "password": password}).
		AssertOK().JSON[struct {
		Token string `json:"token"`
	}]().Token
	return client.NewBrowser().WithToken(token)
}
