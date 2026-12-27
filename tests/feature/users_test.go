package feature_test

import (
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/eventtest"
	"go.laravel.com/factory"
	"go.laravel.com/hash"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/actions"
	"app/database/factories"
	"app/events"
	"app/internal/totp"
	"app/listeners"
	"app/mails"
	"app/models"
	"app/modules/articles"
	"app/modules/media"
	"app/modules/tasks"
)

func TestAdminCanCreateUserWithRole(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	editor, err := model.Query[models.Role]().Where("slug", "=", "editor").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&admin).Post("/admin/users", url.Values{
		"name":       {"Jane"},
		"email":      {"Jane@Example.com"},
		"password":   {"Password123"},
		"role_ids[]": {strconv.FormatInt(editor.ID, 10)},
	}).AssertRedirect("/admin/users")

	jane, err := model.Query[models.User]().Where("email", "=", "jane@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("notifications", db.Values{"user_id": jane.ID, "type": "welcome"})
}

func TestUserPasswordMustBeStrong(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")

	client.ActingAs(&admin).Post("/admin/users", url.Values{
		"name":     {"Weak"},
		"email":    {"weak@example.com"},
		"password": {"password123"},
	}).AssertInvalid("password")
}

func TestUserEmailMustBeUnique(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")

	client.ActingAs(&admin).Post("/admin/users", url.Values{
		"name":     {"Copy"},
		"email":    {"demo@example.com"},
		"password": {"Password123"},
	}).AssertInvalid("email")
}

func TestUpdatingUserWithoutPasswordKeepsIt(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	demo, err := model.Query[models.User]().Where("email", "=", "demo@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&admin).Put("/admin/users/"+strconv.FormatInt(demo.ID, 10), url.Values{
		"name":  {"Renamed"},
		"email": {"demo@example.com"},
	}).AssertRedirect("/admin/users")

	demo, err = model.Query[models.User]().Find(client.Context(), demo.ID)
	if err != nil {
		t.Fatal(err)
	}
	if demo.Name != "Renamed" {
		t.Fatalf("name = %q, want Renamed", demo.Name)
	}
	if !hash.Check("Demo1234", demo.Password) {
		t.Fatal("password changed although none was submitted")
	}
}

func TestAdminPasswordChangeRevokesUserAPIAccessAndSessions(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	demo, err := model.Query[models.User]().Where("email", "=", "demo@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := actions.IssueTokenForUser(client.Context(), demo.ID, "phone", 0); err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&admin).Put("/admin/users/"+strconv.FormatInt(demo.ID, 10), url.Values{
		"name": {"Demo"}, "email": {"demo@example.com"}, "password": {"NewPassword123"},
	}).AssertRedirect("/admin/users")

	client.AssertDatabaseMissing("personal_access_tokens", db.Values{"user_id": demo.ID})
	fresh := reloadUser(t, client, demo.ID)
	if fresh.SessionVersion != demo.SessionVersion+1 {
		t.Fatalf("session version = %d, want %d", fresh.SessionVersion, demo.SessionVersion+1)
	}
}

func TestUserCannotDeleteThemselves(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")

	client.ActingAs(&admin).Delete("/admin/users/" + strconv.FormatInt(admin.ID, 10)).AssertForbidden()
	client.AssertDatabaseHas("users", db.Values{"id": admin.ID})
}

func TestSoftDeletedUserEmailMustBeRestored(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	demo, err := model.Query[models.User]().Where("email", "=", "demo@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := actions.IssueTokenForUser(client.Context(), demo.ID, "phone", 0); err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&admin).Delete("/admin/users/" + strconv.FormatInt(demo.ID, 10)).AssertRedirect("/admin/users")
	client.AssertDatabaseMissing("personal_access_tokens", db.Values{"user_id": demo.ID})
	client.AssertDatabaseHas("users", db.Values{"id": demo.ID})
	if gone, err := model.Query[models.User]().WhereNull("deleted_at").Where("email", "=", "demo@example.com").Exists(client.Context()); err != nil || gone {
		t.Fatalf("soft-deleted user still appears alive: exists=%v err=%v", gone, err)
	}

	client.ActingAs(&admin).Post("/admin/users", url.Values{
		"name":     {"Demo Again"},
		"email":    {"demo@example.com"},
		"password": {"Password123"},
	}).AssertInvalid("email")
}

func TestAdminCanSendUserPasswordReset(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	emails := mailtest.New(client)
	demo, err := model.Query[models.User]().Where("email", "=", "demo@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&admin).
		Post("/admin/users/"+strconv.FormatInt(demo.ID, 10)+"/password-reset", url.Values{}).
		AssertRedirect("/admin/users/" + strconv.FormatInt(demo.ID, 10) + "/edit")
	if sent := emails.Queued[mails.ResetPasswordEmail](); len(sent) != 1 {
		t.Fatalf("expected 1 reset email, got %d", len(sent))
	}
}

func TestAdminCanClearUserTwoFactorAndRevokeSessions(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	demo, err := model.Query[models.User]().Where("email", "=", "demo@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	secret, err := totp.GenerateSecret()
	if err != nil {
		t.Fatal(err)
	}
	now := date.Now(client.Context()).UTC()
	if err := model.Update(client.Context(), &demo, db.Values{
		"two_factor_secret":         secret,
		"two_factor_recovery_codes": []string{},
		"two_factor_confirmed_at":   now,
	}); err != nil {
		t.Fatal(err)
	}
	path := "/admin/users/" + strconv.FormatInt(demo.ID, 10)
	as := client.ActingAs(&admin)
	if _, _, err := actions.IssueTokenForUser(client.Context(), demo.ID, "phone", 0); err != nil {
		t.Fatal(err)
	}

	as.Delete(path + "/two-factor").AssertRedirect(path + "/edit")
	fresh, err := model.Query[models.User]().Find(client.Context(), demo.ID)
	if err != nil {
		t.Fatal(err)
	}
	if fresh.TwoFactorConfirmedAt != nil || fresh.TwoFactorSecret != nil {
		t.Fatal("expected two-factor cleared")
	}
	if fresh.SessionVersion != demo.SessionVersion+1 {
		t.Fatalf("session version = %d, want %d", fresh.SessionVersion, demo.SessionVersion+1)
	}
	client.AssertDatabaseMissing("personal_access_tokens", db.Values{"user_id": demo.ID})

	if _, err := db.Table("users").Where("id", "=", demo.ID).Update(client.Context(), db.Values{"remember_token": "stolen"}); err != nil {
		t.Fatal(err)
	}
	as.From(path+"/edit").Post(path+"/sessions/revoke", url.Values{}).AssertRedirect(path + "/edit")
	client.AssertDatabaseHas("users", db.Values{"id": demo.ID, "remember_token": nil})
}

func TestAdminCanDisableAndEnableAUser(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	demo, err := model.Query[models.User]().Where("email", "=", "demo@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	path := "/admin/users/" + strconv.FormatInt(demo.ID, 10)
	as := client.ActingAs(&admin)

	as.From(path+"/edit").Post(path+"/disable", url.Values{}).AssertRedirect(path + "/edit")
	disabled := reloadUser(t, client, demo.ID)
	if disabled.DisabledAt == nil {
		t.Fatal("expected disabled_at to be set")
	}

	as.From(path + "/edit").Delete(path + "/disable").AssertRedirect(path + "/edit")
	enabled := reloadUser(t, client, demo.ID)
	if enabled.DisabledAt != nil {
		t.Fatal("expected disabled_at to be cleared")
	}
}

func TestAdminCannotDisableThemselves(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	path := "/admin/users/" + strconv.FormatInt(admin.ID, 10)

	client.ActingAs(&admin).From(path+"/edit").Post(path+"/disable", url.Values{}).AssertForbidden()
	if reloadUser(t, client, admin.ID).DisabledAt != nil {
		t.Fatal("expected own account to stay enabled")
	}
}

func TestFailedJobsIndex(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	client.ActingAs(&admin).Get("/admin/failed-jobs").AssertOK().AssertInertia("admin/failed-jobs/Index").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("q", "").Equals("queue", "").Equals("connection", "").
				Has("queues").Has("connections").Has("jobs").Etc()
		})
}

func TestUsersIndexFiltersBySearchAndRole(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	editor, err := model.Query[models.Role]().Where("slug", "=", "editor").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	as := client.ActingAs(&admin)

	as.Get("/admin/users?q=demo").AssertOK().AssertInertia("admin/users/Index").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("q", "demo")
			props.Has("users.data")
		})

	as.Get("/admin/users?role_id=" + strconv.FormatInt(editor.ID, 10)).AssertOK().
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("role_id", float64(editor.ID))
		})

	as.Get("/admin/users?q=nobody-matches-this").AssertOK().
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("users.data", 0)
			props.Equals("users.total", 0)
		})
}

func TestUsersIndexFiltersByDisabledStatus(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	demo, err := model.Query[models.User]().Where("email", "=", "demo@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	alive, err := model.Query[models.User]().WhereNull("deleted_at").Count(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	path := "/admin/users/" + strconv.FormatInt(demo.ID, 10)
	as := client.ActingAs(&admin)

	as.Post(path+"/disable", url.Values{}).AssertRedirect(path + "/edit")

	as.Get("/admin/users?status=disabled").AssertOK().AssertInertia("admin/users/Index").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("status", "disabled")
			props.Count("users.data", 1)
			props.First("users.data", func(user *webtest.JSON) {
				user.Equals("email", "demo@example.com").Etc()
			})
			props.Etc()
		})

	as.Get("/admin/users?status=enabled").AssertOK().
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("status", "enabled")
			props.Equals("users.total", float64(alive-1))
			props.Etc()
		})
}

func TestUserTrashRestoreAndForceDelete(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	demo, err := model.Query[models.User]().Where("email", "=", "demo@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	path := "/admin/users/" + strconv.FormatInt(demo.ID, 10)

	client.ActingAs(&admin).Delete(path).AssertRedirect("/admin/users")
	client.ActingAs(&admin).Get("/admin/users?trash=1").AssertOK().AssertInertia("admin/users/Index").AssertProp("trash", true)
	client.ActingAs(&admin).Post(path+"/restore", url.Values{}).AssertRedirect("/admin/users?trash=1")
	client.AssertDatabaseHas("users", db.Values{"id": demo.ID, "deleted_at": nil})

	client.ActingAs(&admin).Delete(path).AssertRedirect("/admin/users")
	client.ActingAs(&admin).Delete(path + "/force").AssertRedirect("/admin/users?trash=1")
	client.AssertDatabaseMissing("users", db.Values{"id": demo.ID})
}

func TestATrashedUsersEmailStaysTheirsUntilRestored(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	demo, err := model.Query[models.User]().Where("email", "=", "demo@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	path := "/admin/users/" + strconv.FormatInt(demo.ID, 10)
	as := client.ActingAs(&admin)

	as.Delete(path).AssertRedirect("/admin/users")
	as.Post("/admin/users", url.Values{
		"name": {"Taken"}, "email": {"demo@example.com"}, "password": {"Secret123"},
	}).AssertInvalid("email")
	as.Post(path+"/restore", url.Values{}).AssertRedirect("/admin/users?trash=1").
		AssertFlash("status", "User restored.").
		AssertFlashMissing("error")
	client.AssertDatabaseHas("users", db.Values{"id": demo.ID, "email": "demo@example.com", "deleted_at": nil})
	client.AssertDatabaseMissing("users", db.Values{"name": "Taken"})
}

func TestForceDeletingAUserRevokesTheirAPIClients(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	user := userWith(t, client, "integrator@example.com", "api.manage", "articles.view")
	key := apiToken(t, client, "integrator@example.com", "Password123").
		PostJSON("/api/v1/clients", map[string]any{"name": "mine", "scopes": "*"}).
		AssertCreated().JSON[struct {
		Key string `json:"key"`
	}]().Key

	path := "/admin/users/" + strconv.FormatInt(user.ID, 10)
	as := client.ActingAs(&admin)
	as.Delete(path).AssertRedirect("/admin/users")
	as.Delete(path + "/force").AssertRedirect("/admin/users?trash=1")

	client.AssertDatabaseCount("api_clients", 0)
	client.NewBrowser().WithToken(key).GetJSON("/api/v1/users").AssertUnauthorized()
}

func TestForceDeletingAUserKeepsTheirArticlesFilesAndTasks(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	author := userWith(t, client, "author@example.com", "articles.view")
	article := create(t, ctx, &articles.Article{UserID: &author.ID, Title: "Still here"})
	file := create(t, ctx, &media.MediaFile{UserID: &author.ID, Name: "logo.png", Path: "media/logo.png", Mime: "image/png", Size: 1})
	task := create(t, ctx, &tasks.Task{UserID: &author.ID, Title: "Unfinished", Status: tasks.StatusOpen})

	path := "/admin/users/" + strconv.FormatInt(author.ID, 10)
	as := client.ActingAs(&admin)
	as.Delete(path).AssertRedirect("/admin/users")
	as.Delete(path + "/force").AssertRedirect("/admin/users?trash=1")

	client.AssertDatabaseMissing("users", db.Values{"id": author.ID})
	client.AssertDatabaseHas("articles", db.Values{"id": article.ID, "user_id": nil})
	client.AssertDatabaseHas("media_files", db.Values{"id": file.ID, "user_id": nil})
	client.AssertDatabaseHas("tasks", db.Values{"id": task.ID, "user_id": nil})
	as.Get("/admin/articles").AssertOK()
	as.Get("/admin/tasks").AssertOK()
	as.Get("/admin/media").AssertOK()

	editor := userWith(t, client, "editor@example.com", "articles.view", "articles.update")
	edit := "/admin/articles/" + strconv.FormatInt(article.ID, 10) + "/edit"
	client.NewBrowser().ActingAs(&editor).Get(edit).AssertForbidden()
	as.Get(edit).AssertOK()
}

func TestConfiguredMinimumPasswordLengthIsEnforced(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	as.Put("/admin/login-security", url.Values{
		"min_password_length": {"12"}, "lockout_attempts": {"5"}, "lockout_minutes": {"1"}, "session_max_days": {"7"},
		"operation_days": {"60"}, "security_days": {"180"},
	}).AssertRedirect("/admin/login-security")

	as.Post("/admin/users", url.Values{
		"name": {"Short"}, "email": {"short@example.com"}, "password": {"Password123"},
	}).AssertInvalid("password")
	as.Post("/admin/users", url.Values{
		"name": {"Long"}, "email": {"long@example.com"}, "password": {"Password12345"},
	}).AssertRedirect("/admin/users")
}

func TestCreatingUserPublishesUserCreated(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	dispatched := eventtest.New(client, eventtest.Only(events.UserCreated{}))

	client.ActingAs(&admin).Post("/admin/users", url.Values{
		"name": {"Evented"}, "email": {"evented@example.com"}, "password": {"Password123"},
	}).AssertRedirect("/admin/users")

	dispatched.AssertDispatched(func(e events.UserCreated) bool { return e.Email == "evented@example.com" })
}

func TestNewUserIsWelcomed(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	user := client.Create(factories.User)

	if err := listeners.WelcomeNewUser(client.Context(), events.UserCreated{UserID: user.ID}); err != nil {
		t.Fatal(err)
	}

	client.AssertDatabaseHas("notifications", db.Values{"user_id": user.ID, "type": "welcome"})
}

func TestUserListUsesPrefixSearch(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	_ = client.Create(factories.User.State(func(_ *factory.Faker, u *models.User) {
		u.Name = "PrefixMatch"
		u.Email = "prefix-match@example.com"
	}))

	as.Get("/admin/users?q=Prefix").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("users.data", 1).First("users.data", func(row *webtest.JSON) {
			row.Equals("name", "PrefixMatch").Etc()
		})
	})
	as.Get("/admin/users?q=refix").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("users.data", 0)
	})
}
