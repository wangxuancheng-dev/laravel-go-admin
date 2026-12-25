package feature_test

import (
	"net/http"
	"net/url"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"

	"app/actions"
	"app/mails"
	"app/models"
)

func TestUnverifiedUserIsSentToVerificationNotice(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	adminRole, err := model.Query[models.Role]().Where("slug", "=", "admin").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	user, err := actions.CreateUser(client.Context(), actions.UserInput{
		Name: "Pending", Email: "pending@example.com", Password: "Password123",
		RoleIDs: []int64{adminRole.ID}, SkipVerify: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	as := client.ActingAs(&user)
	as.Get("/admin/dashboard").AssertRedirect("/email/verify")
	as.Get("/email/verify").AssertOK().AssertInertia("auth/VerifyEmail")
}

func TestUnverifiedUserCannotIssueOrUseAPIToken(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	adminRole, err := model.Query[models.Role]().Where("slug", "=", "admin").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	user, err := actions.CreateUser(client.Context(), actions.UserInput{
		Name: "API Pending", Email: "api-pending@example.com", Password: "Password123",
		RoleIDs: []int64{adminRole.ID}, SkipVerify: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	client.PostJSON("/api/v1/tokens", map[string]string{
		"email": user.Email, "password": "Password123",
	}).AssertInvalid("email")

	// Token created out-of-band (e.g. before verify was enforced) must still be rejected.
	plain, _, err := actions.IssueTokenForUser(client.Context(), user.ID, "stale", 0)
	if err != nil {
		t.Fatal(err)
	}
	client.NewBrowser().WithToken(plain).GetJSON("/api/v1/me").AssertStatus(http.StatusForbidden)
}

func TestVerifiedUserReachesDashboard(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	client.ActingAs(&admin).Get("/admin/dashboard").AssertOK().AssertInertia("admin/Dashboard")
}

func TestUnverifiedUserCanCorrectTheirEmail(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	emails := mailtest.New(client)
	browser := client.NewBrowser()
	browser.Post("/login", url.Values{
		"email": {admin.Email}, "password": {"Admin123"},
	}).AssertRedirect("/admin/dashboard")

	browser.Post("/admin/profile", url.Values{
		"name": {"Admin"}, "email": {"wrong@example.com"}, "current_password": {"Admin123"},
	}).AssertRedirect("/admin/profile")
	client.AssertDatabaseHas("users", db.Values{
		"id": admin.ID, "email": "wrong@example.com", "email_verified_at": nil,
	})
	browser.Get("/admin/dashboard").AssertRedirect("/email/verify")
	browser.Get("/email/verify").AssertOK().AssertProp("email", "wrong@example.com")

	browser.From("/email/verify").Put("/email/verification-address", url.Values{
		"email": {"correct@example.com"}, "current_password": {"Admin123"},
	}).AssertRedirect("/email/verify")
	client.AssertDatabaseHas("users", db.Values{
		"id": admin.ID, "email": "correct@example.com", "email_verified_at": nil,
	})
	if queued := emails.Queued[mails.VerificationEmail](); len(queued) != 2 {
		t.Fatalf("verification emails = %d, want 2", len(queued))
	}
}
