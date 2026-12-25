package feature_test

import (
	"net/url"
	"strconv"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/models"
	"app/tests"
)

func TestConsoleRequestsRecordLastActive(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)

	as.Get("/admin/profile").AssertOK()
	first := lastActive(t, client, admin.ID)
	if first == nil {
		t.Fatal("expected last_active_at to be set")
	}
	if fresh := reloadUser(t, client, admin.ID); !fresh.UpdatedAt.Equal(admin.UpdatedAt) {
		t.Fatal("activity must not change updated_at")
	}

	client.Travel(30 * time.Second)
	as.Get("/admin/profile").AssertOK()
	if again := lastActive(t, client, admin.ID); !again.Equal(*first) {
		t.Fatalf("expected one write per minute, got %v then %v", first, again)
	}

	client.Travel(2 * time.Minute)
	as.Get("/admin/profile").AssertOK()
	if later := lastActive(t, client, admin.ID); !later.After(*first) {
		t.Fatalf("expected last_active_at to move on, got %v then %v", first, later)
	}
}

func TestImpersonatedSessionsDoNotCountAsActivity(t *testing.T) {
	t.Parallel()
	client, demo := seeded(t, "demo@example.com")

	client.WithSession(map[string]any{"impersonating": map[string]any{"operator": "ops@example.com"}}).
		ActingAs(&demo).Get("/admin/profile").AssertOK()

	if at := lastActive(t, client, demo.ID); at != nil {
		t.Fatalf("expected no activity for an impersonated session, got %v", at)
	}
}

func TestUsersIndexAndDashboardShowWhoIsOnline(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	stale := date.Now(client.Context()).UTC().Add(-10 * time.Minute)
	if _, err := db.Table("users").Where("email", "=", "demo@example.com").
		Update(client.Context(), db.Values{"last_active_at": stale}); err != nil {
		t.Fatal(err)
	}
	as := client.ActingAs(&admin)

	as.Get("/admin/users?online=1").AssertOK().AssertInertia("admin/users/Index").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("online", true)
			props.Count("users.data", 1)
			props.First("users.data", func(user *webtest.JSON) { user.Equals("email", "admin@example.com").Etc() })
			props.Etc()
		})

	as.Get("/admin/dashboard").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("stats.online", float64(1))
		props.Etc()
	})
}

func TestPlatformConsoleShowsOnlineOperators(t *testing.T) {
	t.Parallel()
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

// cookie stands in for redis: neither store can look sessions up by user,
// so only session_version ends them.
var sessionDrivers = []string{"database", "cookie"}

func TestSigningOutAUserEndsTheirSessionAndTakesThemOffline(t *testing.T) {
	t.Parallel()
	for _, driver := range sessionDrivers {
		t.Run(driver, func(t *testing.T) {
			client, admin := seeded(t, "admin@example.com", laraveltest.Env(map[string]string{"SESSION_DRIVER": driver}))
			demo, err := model.Query[models.User]().Where("email", "=", "demo@example.com").First(client.Context())
			if err != nil {
				t.Fatal(err)
			}
			browser := client.NewBrowser()
			browser.Post("/login", url.Values{"email": {demo.Email}, "password": {"Demo1234"}}).AssertAuthenticatedAs(&demo)
			browser.Get("/admin/profile").AssertOK()
			if lastActive(t, client, demo.ID) == nil {
				t.Fatal("expected the signed-in user to be online")
			}

			client.ActingAs(&admin).From("/admin/users?online=1").
				Post("/admin/users/"+strconv.FormatInt(demo.ID, 10)+"/sessions/revoke", url.Values{}).
				AssertRedirect("/admin/users?online=1")

			if at := lastActive(t, client, demo.ID); at != nil {
				t.Fatalf("expected the user off the online list, got %v", at)
			}
			browser.Get("/admin/profile").AssertRedirect("/login")
			browser.Get("/admin/profile").AssertRedirect("/login")

			browser.Post("/login", url.Values{"email": {demo.Email}, "password": {"Demo1234"}}).AssertAuthenticatedAs(&demo)
			browser.Get("/admin/profile").AssertOK()
		})
	}
}

func TestDisablingAUserEndsTheirSessionAndBlocksLogin(t *testing.T) {
	t.Parallel()
	for _, driver := range sessionDrivers {
		t.Run(driver, func(t *testing.T) {
			client, admin := seeded(t, "admin@example.com", laraveltest.Env(map[string]string{"SESSION_DRIVER": driver}))
			demo, err := model.Query[models.User]().Where("email", "=", "demo@example.com").First(client.Context())
			if err != nil {
				t.Fatal(err)
			}
			browser := client.NewBrowser()
			browser.Post("/login", url.Values{"email": {demo.Email}, "password": {"Demo1234"}}).AssertAuthenticatedAs(&demo)
			browser.Get("/admin/profile").AssertOK()

			client.ActingAs(&admin).From("/admin/users").
				Post("/admin/users/"+strconv.FormatInt(demo.ID, 10)+"/disable", url.Values{}).
				AssertRedirect("/admin/users/" + strconv.FormatInt(demo.ID, 10) + "/edit")

			if at := lastActive(t, client, demo.ID); at != nil {
				t.Fatalf("expected the user off the online list, got %v", at)
			}
			browser.Get("/admin/profile").AssertRedirect("/login")
			browser.Post("/login", url.Values{"email": {demo.Email}, "password": {"Demo1234"}}).
				AssertGuest().
				AssertInvalidMessage("email", "These credentials do not match our records.")

			client.ActingAs(&admin).Delete("/admin/users/" + strconv.FormatInt(demo.ID, 10) + "/disable").
				AssertRedirect("/admin/users/" + strconv.FormatInt(demo.ID, 10) + "/edit")
			browser.Post("/login", url.Values{"email": {demo.Email}, "password": {"Demo1234"}}).AssertAuthenticatedAs(&demo)
			browser.Get("/admin/profile").AssertOK()
		})
	}
}

func TestSigningOutOtherSessionsKeepsThisOne(t *testing.T) {
	t.Parallel()
	for _, driver := range sessionDrivers {
		t.Run(driver, func(t *testing.T) {
			client := tests.New(t, laraveltest.Env(map[string]string{"SESSION_DRIVER": driver}))
			client.Seed("database")
			login := url.Values{"email": {"admin@example.com"}, "password": {"Admin123"}}
			here := client.NewBrowser()
			here.Post("/login", login).AssertRedirect("/admin/dashboard")
			elsewhere := client.NewBrowser()
			elsewhere.Post("/login", login).AssertRedirect("/admin/dashboard")

			here.From("/admin/profile").Post("/admin/profile/sessions/logout-others", nil).AssertRedirect("/admin/profile")

			here.Get("/admin/profile").AssertOK()
			elsewhere.Get("/admin/profile").AssertRedirect("/login")
		})
	}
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
