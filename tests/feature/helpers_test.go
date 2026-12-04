package feature_test

import (
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/internal/features"
	"app/models"
	"app/tests"
)

// seeded returns a client with the demo data seeded and the user with the given email.
func seeded(t *testing.T, email string, with ...laraveltest.Option) (*laraveltest.Client, models.User) {
	t.Helper()
	features.Invalidate()
	client := tests.New(t, with...)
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
