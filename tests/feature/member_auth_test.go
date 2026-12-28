package feature_test

import (
	"net/url"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/mails"
	"app/modules/members"
	"app/modules/orders"
)

func TestMemberSignsInAndOutOnPublicPages(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)

	as.Post("/admin/members", url.Values{
		"name": {"Alice"}, "phone": {""}, "email": {"alice@members.test"},
		"note": {""}, "status": {"active"}, "password": {"Password123"},
	}).AssertRedirect("/admin/members")
	client.AssertDatabaseHas("members", db.Values{
		"email": "alice@members.test", "status": "active",
	})
	row, err := model.Query[members.Member]().Where("email", "=", "alice@members.test").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if row.Password == "" || row.Password == "Password123" {
		t.Fatalf("password should be hashed, got %q", row.Password)
	}

	guest := client.NewBrowser()
	guest.Get("/members/login").AssertOK().AssertInertia("public/members/Login")
	guest.Post("/members/login", url.Values{
		"email": {"alice@members.test"}, "password": {"wrong"},
	}).AssertInvalid("email")
	client.AssertDatabaseHas("security_logs", db.Values{"event": "login.failed", "email": "alice@members.test"})

	guest.Post("/members/login", url.Values{
		"email": {"alice@members.test"}, "password": {"Password123"},
	}).AssertRedirect("/members/account")
	client.AssertDatabaseHas("security_logs", db.Values{"event": "login.success", "email": "alice@members.test"})
	guest.Get("/members/account").AssertOK().AssertInertia("public/members/Account").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("member.email", "alice@members.test").Equals("member.name", "Alice").Etc()
		})

	guest.Post("/members/logout", url.Values{}).AssertRedirect("/members/login")
	guest.Get("/members/account").AssertRedirect("/members/login")
}

func TestMemberCanRegisterAndMustVerifyEmail(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	emails := mailtest.New(client)

	guest := client.NewBrowser()
	guest.Get("/members/register").AssertOK().AssertInertia("public/members/Register")
	guest.Post("/members/register", url.Values{
		"name": {"Quinn"}, "email": {"quinn@members.test"},
		"password": {"Password123"}, "password_confirmation": {"Password123"},
	}).AssertRedirect("/members/verify-email")

	row, err := model.Query[members.Member]().Where("email", "=", "quinn@members.test").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if row.EmailVerifiedAt != nil {
		t.Fatal("self-registered member should start unverified")
	}
	guest.Get("/members/account").AssertRedirect("/members/verify-email")

	sent := emails.Queued[mails.VerificationEmail]()
	if len(sent) != 1 {
		t.Fatalf("expected 1 verification email, got %d", len(sent))
	}
	link, err := url.Parse(sent[0].Mailable.URL)
	if err != nil {
		t.Fatal(err)
	}
	token := strings.TrimPrefix(link.Path, "/members/verify-email/")
	if token == "" || token == link.Path {
		t.Fatalf("unexpected verify link path %q", link.Path)
	}
	guest.Get("/members/verify-email/" + token + "?email=quinn@members.test").
		AssertRedirect("/members/account")
	guest.Get("/members/account").AssertOK().AssertInertia("public/members/Account")

	verified, err := model.Query[members.Member]().Where("email", "=", "quinn@members.test").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if verified.EmailVerifiedAt == nil {
		t.Fatal("expected email_verified_at after link")
	}

	// Only the token signs a reader in, and only once.
	guest.Get("/members/verify-email/" + token + "?email=quinn@members.test").
		AssertRedirect("/members/account")
	for _, spent := range []string{token, "made-up"} {
		stranger := client.NewBrowser()
		stranger.GetJSON("/members/verify-email/" + spent + "?email=quinn@members.test").AssertInvalid("email")
		stranger.Get("/members/account").AssertRedirect("/members/login")
	}
}

func TestMemberCanResetPasswordByEmail(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	emails := mailtest.New(client)
	as := client.ActingAs(&admin)
	as.Post("/admin/members", url.Values{
		"name": {"Iris"}, "email": {"iris@members.test"}, "status": {"active"},
		"password": {"Password123"},
	}).AssertRedirect("/admin/members")

	guest := client.NewBrowser()
	guest.Get("/members/forgot-password").AssertOK().AssertInertia("public/members/ForgotPassword")
	guest.Post("/members/forgot-password", url.Values{
		"email": {"iris@members.test"}, "website": {""}, "captcha_token": {""},
	}).AssertRedirect("/members/login")

	sent := emails.Queued[mails.ResetPasswordEmail]()
	if len(sent) != 1 {
		t.Fatalf("expected 1 reset email, got %d", len(sent))
	}
	link, err := url.Parse(sent[0].Mailable.URL)
	if err != nil {
		t.Fatal(err)
	}
	token := strings.TrimPrefix(link.Path, "/members/reset-password/")
	if token == "" || token == link.Path {
		t.Fatalf("unexpected reset link path %q", link.Path)
	}

	app := client.NewBrowser().PostJSON("/api/public/v1/members/tokens", map[string]any{
		"email": "iris@members.test", "password": "Password123", "device_name": "phone",
	}).AssertCreated().JSON[appToken]()
	phone := client.NewBrowser().WithToken(app.Token)
	phone.GetJSON("/api/public/v1/members/me").AssertOK()

	guest.Get("/members/reset-password/" + token + "?email=iris@members.test").
		AssertOK().AssertInertia("public/members/ResetPassword")
	guest.Post("/members/reset-password", url.Values{
		"token": {token}, "email": {"iris@members.test"},
		"password": {"Password456"}, "password_confirmation": {"Password456"},
	}).AssertRedirect("/members/account")
	guest.Get("/members/account").AssertOK()
	phone.GetJSON("/api/public/v1/members/me").AssertUnauthorized()

	other := client.NewBrowser()
	other.Post("/members/login", url.Values{
		"email": {"iris@members.test"}, "password": {"Password123"},
	}).AssertInvalid("email")
	other.Post("/members/login", url.Values{
		"email": {"iris@members.test"}, "password": {"Password456"},
	}).AssertRedirect("/members/account")
}

func TestMemberAccountListsOwnOrders(t *testing.T) {
	t.Parallel()
	registerFakePay()
	client, admin := seeded(t, "admin@example.com")
	product := enableFakePayCollectMethod(t, client)
	as := client.ActingAs(&admin)
	as.Post("/admin/members", url.Values{
		"name": {"Jade"}, "email": {"jade@members.test"}, "status": {"active"},
		"password": {"Password123"},
	}).AssertRedirect("/admin/members")
	row, err := model.Query[members.Member]().Where("email", "=", "jade@members.test").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	guest := client.NewBrowser()
	guest.Post("/members/login", url.Values{
		"email": {"jade@members.test"}, "password": {"Password123"},
	}).AssertRedirect("/members/account")

	placed := guest.PostJSON("/members/orders", map[string]any{
		"source": "local", "source_id": product.ID, "amount": 25,
	}).AssertOK().JSON[placedOrder]()

	order, err := model.Query[orders.Order]().Where("number", "=", placed.Order.Number).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if order.MemberID == nil || *order.MemberID != row.ID {
		t.Fatalf("order member_id = %v, want %d", order.MemberID, row.ID)
	}

	guest.Get("/members/account").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("orders", 1).Equals("orders.0.number", placed.Order.Number).Etc()
	})
}

func TestMemberCannotSignInWhenDisabledOrWithoutPassword(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)

	as.Post("/admin/members", url.Values{
		"name": {"Bob"}, "email": {"bob@members.test"}, "status": {"active"},
		"password": {"Password123"},
	}).AssertRedirect("/admin/members")
	row, err := model.Query[members.Member]().Where("email", "=", "bob@members.test").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	as.Put("/admin/members/"+strconv.FormatInt(row.ID, 10), url.Values{
		"name": {"Bob"}, "email": {"bob@members.test"}, "status": {"disabled"}, "password": {""},
	}).AssertRedirect("/admin/members")

	guest := client.NewBrowser()
	guest.Post("/members/login", url.Values{
		"email": {"bob@members.test"}, "password": {"Password123"},
	}).AssertInvalid("email")

	as.Post("/admin/members", url.Values{
		"name": {"Carol"}, "email": {"carol@members.test"}, "status": {"active"},
	}).AssertRedirect("/admin/members")
	guest.Post("/members/login", url.Values{
		"email": {"carol@members.test"}, "password": {"Password123"},
	}).AssertInvalid("email")
}

func TestMemberUpdatesAccountNameAndPassword(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	as.Post("/admin/members", url.Values{
		"name": {"Dana"}, "email": {"dana@members.test"}, "status": {"active"},
		"password": {"Password123"},
	}).AssertRedirect("/admin/members")

	guest := client.NewBrowser()
	guest.Post("/members/login", url.Values{
		"email": {"dana@members.test"}, "password": {"Password123"},
	}).AssertRedirect("/members/account")

	guest.Put("/members/account", url.Values{
		"name": {"Dana Lee"},
	}).AssertRedirect("/members/account")
	client.AssertDatabaseHas("members", db.Values{"email": "dana@members.test", "name": "Dana Lee"})

	guest.Put("/members/account", url.Values{
		"name": {"Dana Lee"}, "current_password": {"wrong"},
		"password": {"Password456"}, "password_confirmation": {"Password456"},
	}).AssertInvalid("current_password")

	guest.Put("/members/account", url.Values{
		"name": {"Dana Lee"}, "current_password": {"Password123"},
		"password": {"Password456"}, "password_confirmation": {"Password456"},
	}).AssertRedirect("/members/account")
	// This device stays signed in with the new fingerprint.
	guest.Get("/members/account").AssertOK()

	other := client.NewBrowser()
	other.Post("/members/login", url.Values{
		"email": {"dana@members.test"}, "password": {"Password123"},
	}).AssertInvalid("email")
	other.Post("/members/login", url.Values{
		"email": {"dana@members.test"}, "password": {"Password456"},
	}).AssertRedirect("/members/account")
}

func TestAdminRequiresEmailWhenSettingMemberPassword(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	as.Post("/admin/members", url.Values{
		"name": {"Eve"}, "status": {"active"}, "password": {"Password123"},
	}).AssertInvalid("email")
}

func TestAdminPasswordChangeEndsOtherMemberSessions(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	as.Post("/admin/members", url.Values{
		"name": {"Helen"}, "email": {"helen@members.test"}, "status": {"active"},
		"password": {"Password123"},
	}).AssertRedirect("/admin/members")
	row, err := model.Query[members.Member]().Where("email", "=", "helen@members.test").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	guest := client.NewBrowser()
	guest.Post("/members/login", url.Values{
		"email": {"helen@members.test"}, "password": {"Password123"},
	}).AssertRedirect("/members/account")
	guest.Get("/members/account").AssertOK()

	as.Put("/admin/members/"+strconv.FormatInt(row.ID, 10), url.Values{
		"name": {"Helen"}, "email": {"helen@members.test"}, "status": {"active"},
		"password": {"Password456"},
	}).AssertRedirect("/admin/members")
	guest.Get("/members/account").AssertRedirect("/members/login")

	guest.Post("/members/login", url.Values{
		"email": {"helen@members.test"}, "password": {"Password456"},
	}).AssertRedirect("/members/account")
}

func TestClearingMemberEmailEndsVisitorSession(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	as.Post("/admin/members", url.Values{
		"name": {"Gus"}, "email": {"gus@members.test"}, "status": {"active"},
		"password": {"Password123"},
	}).AssertRedirect("/admin/members")
	row, err := model.Query[members.Member]().Where("email", "=", "gus@members.test").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	guest := client.NewBrowser()
	guest.Post("/members/login", url.Values{
		"email": {"gus@members.test"}, "password": {"Password123"},
	}).AssertRedirect("/members/account")
	guest.Get("/members/account").AssertOK()

	as.Put("/admin/members/"+strconv.FormatInt(row.ID, 10), url.Values{
		"name": {"Gus"}, "email": {""}, "status": {"active"}, "password": {""},
	}).AssertRedirect("/admin/members")
	guest.Get("/members/account").AssertRedirect("/members/login")
}

func TestMemberAPIUpdateKeepsOwnEmail(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	api := apiToken(t, client, "admin@example.com", "Admin123")

	created := api.PostJSON("/api/v1/members", map[string]any{
		"name": "Fran", "email": "fran@members.test", "status": "active",
		"password": "Password123",
	}).AssertCreated().JSON[struct {
		ID int64 `json:"id"`
	}]()

	api.PutJSON("/api/v1/members/"+strconv.FormatInt(created.ID, 10), map[string]any{
		"name": "Fran Lee", "email": "fran@members.test", "status": "active",
	}).AssertOK().AssertJSON(map[string]any{
		"name": "Fran Lee", "email": "fran@members.test", "can_sign_in": true,
	})
	api.PostJSON("/api/v1/members", map[string]any{"name": "Gus", "status": "active"}).
		AssertCreated().AssertJSONPath("can_sign_in", false)
}

// Two requests can both pass validation, so the database has the last word.
func TestMemberEmailIsUniqueInTheDatabase(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	add := func(email string) error {
		return model.Create(client.Context(), &members.Member{Name: "Kim", Email: email, Status: members.StatusActive})
	}
	for _, email := range []string{"", "", "kim@members.test"} {
		if err := add(email); err != nil {
			t.Fatalf("%q: %v", email, err)
		}
	}
	if err := add("kim@members.test"); !db.IsUniqueViolation(err) {
		t.Errorf("a second member took the email: %v", err)
	}
}
