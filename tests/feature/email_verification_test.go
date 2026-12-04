package feature_test

import (
	"net/http"
	"testing"

	"go.laravel.com/model"

	"app/actions"
	"app/models"
)

func TestUnverifiedUserIsSentToVerificationNotice(t *testing.T) {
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
	as.Get("/dashboard").AssertRedirect("/email/verify")
	as.Get("/email/verify").AssertOK().AssertInertia("auth/VerifyEmail")
}

func TestUnverifiedUserCannotIssueOrUseAPIToken(t *testing.T) {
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
	client, admin := seeded(t, "admin@example.com")
	client.ActingAs(&admin).Get("/dashboard").AssertOK().AssertInertia("admin/Dashboard")
}
