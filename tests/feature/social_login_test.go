package feature_test

import (
	"slices"
	"testing"

	"go.laravel.com/auth/social"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
)

var feishuCredentials = laraveltest.Env(map[string]string{
	"FEISHU_CLIENT_ID":     "cli_123",
	"FEISHU_CLIENT_SECRET": "secret",
})

func TestTheLoginPageOffersFeishuOnceItsCredentialsAreSet(t *testing.T) {
	without, _ := seeded(t, "admin@example.com")
	with, _ := seeded(t, "admin@example.com", feishuCredentials)

	if got := without.Get("/login").AssertOK().Prop[[]string]("social_providers"); slices.Contains(got, "feishu") {
		t.Fatalf("offers %v without credentials", got)
	}
	if got := with.Get("/login").AssertOK().Prop[[]string]("social_providers"); !slices.Contains(got, "feishu") {
		t.Fatalf("offers %v, want feishu", got)
	}
}

func TestFeishuLoginLinksTheAccountWithTheVerifiedEmail(t *testing.T) {
	client, admin := seeded(t, "admin@example.com", feishuCredentials)

	client.FakeSocial("feishu", &social.Profile{
		Provider:      "feishu",
		ID:            "on_1",
		Email:         "admin@example.com",
		EmailVerified: true,
	}).Get("/auth/feishu/callback").AssertRedirect("/dashboard")

	client.Get("/dashboard").AssertOK()
	client.AssertDatabaseHas("users", db.Values{"id": admin.ID, "provider": "feishu", "provider_id": "on_1"})
}

func TestFeishuLoginRefusesAnEmailFromAnUntrustedOrganization(t *testing.T) {
	client, admin := seeded(t, "admin@example.com", feishuCredentials)

	client.FakeSocial("feishu", &social.Profile{
		Provider: "feishu",
		ID:       "on_2",
		Email:    "admin@example.com",
	}).Get("/auth/feishu/callback").AssertRedirect("/login")

	client.Get("/dashboard").AssertRedirect("/login")
	client.AssertDatabaseMissing("users", db.Values{"id": admin.ID, "provider": "feishu"})
}
