package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/models"
)

func TestConsoleRequestsRecordLastActive(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)

	as.Get("/profile").AssertOK()
	first := lastActive(t, client, admin.ID)
	if first == nil {
		t.Fatal("expected last_active_at to be set")
	}
	if fresh := reloadUser(t, client, admin.ID); !fresh.UpdatedAt.Equal(admin.UpdatedAt) {
		t.Fatal("activity must not change updated_at")
	}

	client.Travel(30 * time.Second)
	as.Get("/profile").AssertOK()
	if again := lastActive(t, client, admin.ID); !again.Equal(*first) {
		t.Fatalf("expected one write per minute, got %v then %v", first, again)
	}

	client.Travel(2 * time.Minute)
	as.Get("/profile").AssertOK()
	if later := lastActive(t, client, admin.ID); !later.After(*first) {
		t.Fatalf("expected last_active_at to move on, got %v then %v", first, later)
	}
}

func TestImpersonatedSessionsDoNotCountAsActivity(t *testing.T) {
	client, demo := seeded(t, "demo@example.com")

	client.WithSession(map[string]any{"impersonating": map[string]any{"operator": "ops@example.com"}}).
		ActingAs(&demo).Get("/profile").AssertOK()

	if at := lastActive(t, client, demo.ID); at != nil {
		t.Fatalf("expected no activity for an impersonated session, got %v", at)
	}
}

func TestUsersIndexAndDashboardShowWhoIsOnline(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	stale := time.Now().UTC().Add(-10 * time.Minute)
	if _, err := db.Table("users").Where("email", "=", "demo@example.com").
		Update(client.Context(), db.Values{"last_active_at": stale}); err != nil {
		t.Fatal(err)
	}
	as := client.ActingAs(&admin)

	as.Get("/users?online=1").AssertOK().AssertInertia("admin/users/Index").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("online", true)
			props.Count("users.data", 1)
			props.First("users.data", func(user *webtest.JSON) { user.Equals("email", "admin@example.com").Etc() })
			props.Etc()
		})

	as.Get("/dashboard").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("stats.online", float64(1))
		props.Etc()
	})
}

func TestPlatformConsoleShowsOnlineOperators(t *testing.T) {
	client, admin := seeded(t, "admin@example.com", tenancyOn)
	as := client.ActingAs(&admin)

	as.Get(platformURL + "/platform/dashboard").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("stats.online", float64(1))
		props.Etc()
	})
	as.Get(platformURL + "/platform/users?online=1").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("users.data", 1)
		props.Etc()
	})
}

func lastActive(t *testing.T, client *laraveltest.Client, id int64) *time.Time {
	t.Helper()
	return reloadUser(t, client, id).LastActiveAt
}

func reloadUser(t *testing.T, client *laraveltest.Client, id int64) models.User {
	t.Helper()
	user, err := model.Query[models.User]().Find(client.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return user
}
