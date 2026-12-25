package feature_test

import (
	"net/url"
	"strconv"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/actions"
	"app/models"
)

const chromeOnWindows = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

func signInAs(browser *laraveltest.Client, email, password string) *laraveltest.Client {
	browser.Post("/login", url.Values{"email": {email}, "password": {password}}).AssertRedirect("/admin/dashboard")
	return browser
}

func userSessions(t *testing.T, client *laraveltest.Client, userID int64) []models.UserSession {
	t.Helper()
	rows, err := model.Query[models.UserSession]().Where("user_id", "=", userID).OrderBy("id").Get(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func demoUser(t *testing.T, client *laraveltest.Client) models.User {
	t.Helper()
	demo, err := model.Query[models.User]().Where("email", "=", "demo@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	return demo
}

func TestTheProfileListsEachSignedInBrowser(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	laptop := signInAs(client.NewBrowser().WithHeader("User-Agent", chromeOnWindows), "admin@example.com", "Admin123")
	signInAs(client.NewBrowser(), "admin@example.com", "Admin123")

	if rows := userSessions(t, client, admin.ID); len(rows) != 2 {
		t.Fatalf("expected a row per browser, got %d", len(rows))
	}
	laptop.Get("/admin/profile").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("sessions", 2)
		props.First("sessions", func(s *webtest.JSON) {
			s.Equals("current", true).Equals("browser", "Chrome").Equals("os", "Windows").Etc()
		})
		props.Etc()
	})
}

func TestSigningOutOneBrowserEndsOnlyThatBrowser(t *testing.T) {
	t.Parallel()
	for _, driver := range sessionDrivers {
		t.Run(driver, func(t *testing.T) {
			client, admin := seeded(t, "admin@example.com", laraveltest.Env(map[string]string{"SESSION_DRIVER": driver}))
			laptop := signInAs(client.NewBrowser(), "admin@example.com", "Admin123")
			phone := signInAs(client.NewBrowser(), "admin@example.com", "Admin123")
			rows := userSessions(t, client, admin.ID)

			laptop.Delete("/admin/profile/sessions/" + strconv.FormatInt(rows[1].ID, 10)).AssertRedirect("/admin/profile")

			phone.Get("/admin/profile").AssertRedirect("/login").AssertGuest().
				AssertCookieExpired("remember_web").AssertCookieExpired("signed_in")
			phone.Get("/admin/profile").AssertRedirect("/login")
			laptop.Get("/admin/profile").AssertOK()
			if left := userSessions(t, client, admin.ID); len(left) != 1 || left[0].ID != rows[0].ID {
				t.Fatalf("expected only the laptop left, got %+v", left)
			}
		})
	}
}

func TestAnAdministratorSignsOneBrowserOutAndTheOwnerIsTold(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	demo := demoUser(t, client)
	phone := signInAs(client.NewBrowser(), demo.Email, "Demo1234")
	row := userSessions(t, client, demo.ID)[0]
	path := "/admin/users/" + strconv.FormatInt(demo.ID, 10)

	client.ActingAs(&admin).Get(path + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("sessions", 1)
		props.Etc()
	})
	client.ActingAs(&admin).From(path + "/edit").
		Delete(path + "/sessions/" + strconv.FormatInt(row.ID, 10)).AssertRedirect(path + "/edit")

	phone.Get("/admin/profile").AssertRedirect("/login")
	client.AssertDatabaseHas("security_logs", db.Values{"user_id": demo.ID, "event": models.SecSessionRevoked})
	client.AssertDatabaseHas("notifications", db.Values{"user_id": demo.ID})
}

func TestABrowserOfAnotherUserCannotBeSignedOutThroughSomeoneElse(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	demo := demoUser(t, client)
	signInAs(client.NewBrowser(), "admin@example.com", "Admin123")
	adminRow := userSessions(t, client, admin.ID)[0]
	signInAs(client.NewBrowser(), demo.Email, "Demo1234")

	client.ActingAs(&admin).Delete("/admin/users/" + strconv.FormatInt(demo.ID, 10) + "/sessions/" + strconv.FormatInt(adminRow.ID, 10)).
		AssertNotFound()
	client.ActingAs(&demo).Delete("/admin/profile/sessions/" + strconv.FormatInt(adminRow.ID, 10)).AssertNotFound()
	if rows := userSessions(t, client, admin.ID); len(rows) != 1 {
		t.Fatal("expected the admin's browser to stay signed in")
	}
}

func TestSigningOutAndSigningOutOthersDropTheirRows(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	laptop := signInAs(client.NewBrowser(), "admin@example.com", "Admin123")
	phone := signInAs(client.NewBrowser(), "admin@example.com", "Admin123")
	tablet := signInAs(client.NewBrowser(), "admin@example.com", "Admin123")
	kept := userSessions(t, client, admin.ID)[0]

	tablet.Post("/logout", nil).AssertRedirect("/login")
	if rows := userSessions(t, client, admin.ID); len(rows) != 2 {
		t.Fatalf("expected sign-out to drop its row, got %d", len(rows))
	}

	laptop.Post("/admin/profile/sessions/logout-others", nil).AssertRedirect("/admin/profile")
	if rows := userSessions(t, client, admin.ID); len(rows) != 1 || rows[0].ID != kept.ID {
		t.Fatalf("expected only the laptop left, got %+v", rows)
	}
	phone.Get("/admin/profile").AssertRedirect("/login")
	laptop.Get("/admin/profile").AssertOK()
}

func TestSigningOutOneRememberedBrowserKeepsTheOthersRememberCookie(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	login := url.Values{"email": {"admin@example.com"}, "password": {"Admin123"}, "remember": {"1"}}

	laptop := client.NewBrowser()
	laptop.Post("/login", login).AssertRedirect("/admin/dashboard")
	phone := client.NewBrowser()
	phone.Post("/login", login).AssertRedirect("/admin/dashboard")

	laptop.Post("/logout", nil).AssertRedirect("/login").AssertGuest()

	client.Travel(3 * 24 * time.Hour)
	phone.Get("/admin/dashboard").AssertOK().AssertAuthenticatedAs(&admin)
	laptop.Get("/admin/dashboard").AssertRedirect("/login").AssertGuest()
}

func TestARememberedBrowserKeepsItsRowAndCanStillBeSignedOut(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	remembered := client.NewBrowser()
	remembered.Post("/login", url.Values{
		"email": {"admin@example.com"}, "password": {"Admin123"}, "remember": {"1"},
	}).AssertRedirect("/admin/dashboard")
	row := userSessions(t, client, admin.ID)[0]

	// The session idles out; remember-me restores it onto the same row.
	client.Travel(3 * 24 * time.Hour)
	remembered.Get("/admin/dashboard").AssertOK().AssertAuthenticatedAs(&admin)
	if rows := userSessions(t, client, admin.ID); len(rows) != 1 || rows[0].ID != row.ID {
		t.Fatalf("expected the restored session on its row, got %+v", rows)
	}

	client.Travel(3 * 24 * time.Hour)
	if _, err := actions.EndDevice(client.Context(), admin.ID, row.ID); err != nil {
		t.Fatal(err)
	}
	remembered.Get("/admin/dashboard").AssertRedirect("/login").AssertGuest()
}

func TestImpersonatedSessionsListNoBrowser(t *testing.T) {
	t.Parallel()
	client, demo := seeded(t, "demo@example.com")

	client.WithSession(map[string]any{"impersonating": map[string]any{"operator": "ops@example.com"}}).
		ActingAs(&demo).Get("/admin/profile").AssertOK()

	if rows := userSessions(t, client, demo.ID); len(rows) != 0 {
		t.Fatalf("expected no row for an impersonated session, got %d", len(rows))
	}
}

func TestOldSignInRowsArePruned(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	signInAs(client.NewBrowser(), "admin@example.com", "Admin123")

	client.Travel(8 * 24 * time.Hour)
	signInAs(client.NewBrowser(), "admin@example.com", "Admin123")
	n, err := actions.PruneDevices(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 || len(userSessions(t, client, admin.ID)) != 1 {
		t.Fatalf("expected the 8-day-old sign-in pruned, pruned %d", n)
	}
}

func newDeviceAlerts(t *testing.T, client *laraveltest.Client, userID int64) int {
	t.Helper()
	n, err := model.Query[models.SecurityLog]().Where("user_id", "=", userID).Where("event", "=", models.SecNewDevice).Count(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestSigningInOnANewBrowserTellsTheOwner(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	login := url.Values{"email": {"admin@example.com"}, "password": {"Admin123"}}

	laptop := client.NewBrowser()
	laptop.Post("/login", login).AssertRedirect("/admin/dashboard").AssertCookiePresent(actions.KnownDeviceCookie)
	if n := newDeviceAlerts(t, client, admin.ID); n != 0 {
		t.Fatalf("the first browser an account is seen on is no news, got %d alerts", n)
	}

	laptop.Post("/logout", nil).AssertRedirect("/login")
	laptop.Post("/login", login).AssertRedirect("/admin/dashboard")
	if n := newDeviceAlerts(t, client, admin.ID); n != 0 {
		t.Fatalf("signing in again on the same browser is no news, got %d alerts", n)
	}

	client.NewBrowser().WithHeader("User-Agent", chromeOnWindows).Post("/login", login).AssertRedirect("/admin/dashboard")
	if n := newDeviceAlerts(t, client, admin.ID); n != 1 {
		t.Fatalf("expected one new-browser alert, got %d", n)
	}
	client.AssertDatabaseHas("notifications", db.Values{"user_id": admin.ID})
}

func TestABrowserSignedOutByItsOwnerIsNewAgain(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	login := url.Values{"email": {"admin@example.com"}, "password": {"Admin123"}}
	signInAs(client.NewBrowser(), "admin@example.com", "Admin123")
	stolen := signInAs(client.NewBrowser(), "admin@example.com", "Admin123")
	alerts := newDeviceAlerts(t, client, admin.ID)
	rows := userSessions(t, client, admin.ID)

	if _, err := actions.EndDevice(client.Context(), admin.ID, rows[1].ID); err != nil {
		t.Fatal(err)
	}
	stolen.Get("/admin/profile").AssertRedirect("/login")
	stolen.Post("/login", login).AssertRedirect("/admin/dashboard")

	if n := newDeviceAlerts(t, client, admin.ID); n != alerts+1 {
		t.Fatalf("expected signing back in on a signed-out browser to alert, got %d then %d", alerts, n)
	}
}

func TestSigningOutOthersKeepsThisBrowserKnown(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	laptop := signInAs(client.NewBrowser(), "admin@example.com", "Admin123")
	signInAs(client.NewBrowser(), "admin@example.com", "Admin123")

	laptop.Post("/admin/profile/sessions/logout-others", nil).AssertRedirect("/admin/profile")
	known, err := model.Query[models.KnownDevice]().Where("user_id", "=", admin.ID).Count(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if known != 1 {
		t.Fatalf("expected only the laptop known, got %d", known)
	}

	alerts := newDeviceAlerts(t, client, admin.ID)
	laptop.Post("/logout", nil).AssertRedirect("/login")
	signInAs(laptop, "admin@example.com", "Admin123")
	if n := newDeviceAlerts(t, client, admin.ID); n != alerts {
		t.Fatal("signing in again on the kept browser must not alert")
	}
}
