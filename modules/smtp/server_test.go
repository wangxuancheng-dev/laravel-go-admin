package smtp_test

import (
	"context"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"

	"app/internal/features"
	"app/mails"
	"app/modules/settings"
	"app/modules/smtp"
	"app/tests"
	"plugins/smtp/smtptest"
)

var privateMailServers = laraveltest.Env(map[string]string{"WORKSPACE_MAIL_PRIVATE_SERVERS": "true"})

// useMailServer saves a workspace server at port on this machine. It skips

// the form, which requires TLS that smtptest doesn't speak.

func useMailServer(t *testing.T, ctx context.Context, port int) {
	t.Helper()
	err := settings.PutMany(ctx, map[string]string{
		smtp.KeyHost:        "127.0.0.1",
		smtp.KeyPort:        strconv.Itoa(port),
		smtp.KeyEncryption:  "none",
		smtp.KeyFromAddress: "news@acme.test",
	})
	if err != nil {
		t.Fatal(err)
	}
}

func closedPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	return port
}

func renderTo(t *testing.T, ctx context.Context, to string, mailable mail.Mailable) *mail.Email {
	t.Helper()
	email, err := mail.To(mail.Addr(to)).Render(ctx, mailable)
	if err != nil {
		t.Fatal(err)
	}
	return email
}

func TestAdminSavesTheMailServerWithAnEncryptedPassword(t *testing.T) {
	client, admin := tests.Seeded(t, "admin@example.com")

	client.ActingAs(&admin).Put("/settings/mail-server", url.Values{
		"host": {"smtp.acme.test"}, "port": {"587"}, "encryption": {"starttls"},
		"username": {"mailer"}, "password": {"hunter2"}, "from_address": {"News@Acme.test"},
	}).AssertRedirect("/settings")

	client.AssertDatabaseHas("settings", db.Values{"key": smtp.KeyFromAddress, "value": "news@acme.test"})
	client.AssertDatabaseMissing("settings", db.Values{"key": smtp.KeyPassword, "value": "hunter2"})
	page := client.ActingAs(&admin).Get("/settings").AssertOK()
	server := tests.Section(t, page, "smtp")["server"].(map[string]any)
	if server["host"] != "smtp.acme.test" || server["has_password"] != true {
		t.Fatalf("server = %v", server)
	}
	if strings.Contains(page.Body, "hunter2") {
		t.Fatal("the settings page shows the password")
	}

	client.ActingAs(&admin).Put("/settings/mail-server", url.Values{"host": {""}}).AssertRedirect("/settings")
	if _, ok, _ := smtp.LoadServer(client.Context()); ok {
		t.Fatal("an empty host should turn the server off")
	}
}

func TestTheMailServerFormRefusesUnsafeSettings(t *testing.T) {
	client, admin := tests.Seeded(t, "admin@example.com")

	client.ActingAs(&admin).Put("/settings/mail-server", url.Values{
		"host": {"http://10.0.0.1/"}, "port": {"6379"}, "encryption": {"none"}, "from_address": {"x"},
	}).AssertInvalid("host", "port", "encryption", "from_address")
}

func TestOnlyPlansWithCustomMailOfferTheMailServer(t *testing.T) {
	client, _ := tests.Seeded(t, "admin@example.com", tests.TenancyOn, tests.TenantStorage(t))
	tenant := tests.ProvisionAcme(t, client)
	owner := tests.AcmeOwner(t, client)
	form := url.Values{"host": {"smtp.acme.test"}, "port": {"587"}, "encryption": {"starttls"}, "from_address": {"news@acme.test"}}

	tests.OnPlan(t, client, &tenant, "pro")
	if _, ok := tests.FindSection(owner.Get(tests.AcmeURL+"/settings").AssertOK(), "smtp"); ok {
		t.Fatal("a plan without custom mail shows the mail server")
	}
	owner.Put(tests.AcmeURL+"/settings/mail-server", form).AssertForbidden()

	tests.OnPlan(t, client, &tenant, "enterprise")
	owner.Put(tests.AcmeURL+"/settings/mail-server", form).AssertRedirect(tests.AcmeURL + "/settings")
}

func TestWorkspaceEmailIsQueuedThroughTheWorkspaceMailer(t *testing.T) {
	client, user := tests.Seeded(t, "demo@example.com")
	emails := mailtest.New(client)

	client.Post("/forgot-password", url.Values{"email": {user.Email}}).AssertRedirect("/")

	queued := emails.Queued[auth.ResetPasswordEmail]()
	if len(queued) != 1 || queued[0].Mailer != mails.WorkspaceMailer {
		t.Fatalf("queued %+v", queued)
	}
}

func TestTheWorkspaceServerDeliversItsEmail(t *testing.T) {
	client, _ := tests.Seeded(t, "demo@example.com", privateMailServers)
	server := smtptest.New(t)
	useMailServer(t, client.Context(), server.Port())

	email := renderTo(t, client.Context(), "ada@example.com", mail.Message{Subject: "Hello", Text: "Hi"})
	if err := (mails.Workspace{}).Send(client.Context(), email); err != nil {
		t.Fatal(err)
	}

	got := server.Last()
	if !strings.Contains(got.From, "news@acme.test") || !strings.Contains(got.Data, "Subject: Hello") {
		t.Fatalf("delivered %+v", got)
	}
}

func TestAWorkspaceServerOnAPrivateAddressIsRefusedByDefault(t *testing.T) {
	client, _ := tests.Seeded(t, "demo@example.com")
	server := smtptest.New(t)
	useMailServer(t, client.Context(), server.Port())

	email := renderTo(t, client.Context(), "ada@example.com", mail.Message{Subject: "Hello", Text: "Hi"})
	if err := (mails.Workspace{}).Send(client.Context(), email); err == nil {
		t.Fatal("sent to a private address")
	}
	if got := server.Last(); got.Data != "" {
		t.Fatal("the server received the email")
	}
}

func TestPasswordResetFallsBackToThePlatformWhenTheServerFails(t *testing.T) {
	client, _ := tests.Seeded(t, "demo@example.com", privateMailServers)
	emails := mailtest.New(client)
	useMailServer(t, client.Context(), closedPort(t))

	reset := renderTo(t, client.Context(), "ada@example.com", auth.ResetPasswordEmail{URL: "https://example.com/reset"})
	if err := (mails.Workspace{}).Send(client.Context(), reset); err != nil {
		t.Fatalf("the reset email failed: %v", err)
	}
	if len(emails.Emails()) != 1 {
		t.Fatalf("the platform sent %d emails", len(emails.Emails()))
	}
	if server, _, _ := smtp.LoadServer(client.Context()); server.LastError == "" {
		t.Fatal("the failure wasn't recorded")
	}

	notice := renderTo(t, client.Context(), "ada@example.com", mail.Message{Subject: "Hello", Text: "Hi"})
	if err := (mails.Workspace{}).Send(client.Context(), notice); err == nil {
		t.Fatal("an ordinary email should fail with the server")
	}
	if len(emails.Emails()) != 1 {
		t.Fatal("an ordinary email fell back to the platform")
	}
}

func TestWithoutAServerWorkspaceEmailGoesThroughThePlatform(t *testing.T) {
	client, _ := tests.Seeded(t, "demo@example.com")
	emails := mailtest.New(client)

	email := renderTo(t, client.Context(), "ada@example.com", mail.Message{Subject: "Hello", Text: "Hi"})
	if err := (mails.Workspace{}).Send(client.Context(), email); err != nil {
		t.Fatal(err)
	}

	if len(emails.Emails()) != 1 {
		t.Fatalf("the platform sent %d emails", len(emails.Emails()))
	}
}

// A settings manager could otherwise read every password reset link through
// a mail server of their own.
func TestOnlySecurityManagersChangeTheMailServer(t *testing.T) {
	client, _ := tests.Seeded(t, "admin@example.com")
	manager := tests.UserWith(t, client, "manager@example.com", "settings.view", "settings.manage")

	client.ActingAs(&manager).Put("/settings/mail-server", url.Values{
		"host": {"smtp.evil.test"}, "port": {"587"}, "encryption": {"starttls"}, "from_address": {"x@evil.test"},
	}).AssertForbidden()
}

func TestOnlyEnterprisePlansIncludeCustomMailByDefault(t *testing.T) {
	client, _ := tests.Seeded(t, "admin@example.com")
	features.Invalidate(client.Context())
	features.EnsureLoaded(client.Context())

	for plan, want := range map[string]bool{"free": false, "pro": false, "enterprise": true} {
		if got := slices.Contains(features.FeaturesFor(plan), smtp.CustomMail); got != want {
			t.Errorf("plan %s includes custom_mail: %v, want %v", plan, got, want)
		}
	}
}
