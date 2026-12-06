package feature_test

import (
	"context"
	"net"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"

	"app/mails"
	"app/modules/settings"
	"plugins/smtp/smtptest"
)

var privateMailServers = laraveltest.Env(map[string]string{"WORKSPACE_MAIL_PRIVATE_SERVERS": "true"})

// useMailServer saves a workspace server at port on this machine. It skips
// the form, which requires TLS that smtptest doesn't speak.
func useMailServer(t *testing.T, ctx context.Context, port int) {
	t.Helper()
	err := settings.PutMany(ctx, map[string]string{
		settings.KeyMailHost:        "127.0.0.1",
		settings.KeyMailPort:        strconv.Itoa(port),
		settings.KeyMailEncryption:  "none",
		settings.KeyMailFromAddress: "news@acme.test",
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
	client, admin := seeded(t, "admin@example.com")

	client.ActingAs(&admin).Put("/settings/mail-server", url.Values{
		"host": {"smtp.acme.test"}, "port": {"587"}, "encryption": {"starttls"},
		"username": {"mailer"}, "password": {"hunter2"}, "from_address": {"News@Acme.test"},
	}).AssertRedirect("/settings")

	client.AssertDatabaseHas("settings", db.Values{"key": settings.KeyMailFromAddress, "value": "news@acme.test"})
	client.AssertDatabaseMissing("settings", db.Values{"key": settings.KeyMailPassword, "value": "hunter2"})
	page := client.ActingAs(&admin).Get("/settings").AssertOK().
		AssertProp("mail_server.host", "smtp.acme.test").
		AssertProp("mail_server.has_password", true)
	if strings.Contains(page.Body, "hunter2") {
		t.Fatal("the settings page shows the password")
	}

	client.ActingAs(&admin).Put("/settings/mail-server", url.Values{"host": {""}}).AssertRedirect("/settings")
	if _, ok, _ := settings.LoadMailServer(client.Context()); ok {
		t.Fatal("an empty host should turn the server off")
	}
}

func TestTheMailServerFormRefusesUnsafeSettings(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")

	client.ActingAs(&admin).Put("/settings/mail-server", url.Values{
		"host": {"http://10.0.0.1/"}, "port": {"6379"}, "encryption": {"none"}, "from_address": {"x"},
	}).AssertInvalid("host", "port", "encryption", "from_address")
}

func TestOnlyPlansWithCustomMailOfferTheMailServer(t *testing.T) {
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	owner := acmeOwner(t, client)
	form := url.Values{"host": {"smtp.acme.test"}, "port": {"587"}, "encryption": {"starttls"}, "from_address": {"news@acme.test"}}

	onPlan(t, client, &tenant, "pro")
	owner.Get(acmeURL+"/settings").AssertOK().AssertProp("mail_server_enabled", false)
	owner.Put(acmeURL+"/settings/mail-server", form).AssertForbidden()

	onPlan(t, client, &tenant, "enterprise")
	owner.Put(acmeURL+"/settings/mail-server", form).AssertRedirect(acmeURL + "/settings")
}

func TestWorkspaceEmailIsQueuedThroughTheWorkspaceMailer(t *testing.T) {
	client, user := seeded(t, "demo@example.com")
	emails := mailtest.New(client)

	client.Post("/forgot-password", url.Values{"email": {user.Email}}).AssertRedirect("/")

	queued := emails.Queued[auth.ResetPasswordEmail]()
	if len(queued) != 1 || queued[0].Mailer != mails.WorkspaceMailer {
		t.Fatalf("queued %+v", queued)
	}
}

func TestTheWorkspaceServerDeliversItsEmail(t *testing.T) {
	client, _ := seeded(t, "demo@example.com", privateMailServers)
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
	client, _ := seeded(t, "demo@example.com")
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
	client, _ := seeded(t, "demo@example.com", privateMailServers)
	emails := mailtest.New(client)
	useMailServer(t, client.Context(), closedPort(t))

	reset := renderTo(t, client.Context(), "ada@example.com", auth.ResetPasswordEmail{URL: "https://example.com/reset"})
	if err := (mails.Workspace{}).Send(client.Context(), reset); err != nil {
		t.Fatalf("the reset email failed: %v", err)
	}
	if len(emails.Emails()) != 1 {
		t.Fatalf("the platform sent %d emails", len(emails.Emails()))
	}
	if server, _, _ := settings.LoadMailServer(client.Context()); server.LastError == "" {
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
	client, _ := seeded(t, "demo@example.com")
	emails := mailtest.New(client)

	email := renderTo(t, client.Context(), "ada@example.com", mail.Message{Subject: "Hello", Text: "Hi"})
	if err := (mails.Workspace{}).Send(client.Context(), email); err != nil {
		t.Fatal(err)
	}

	if len(emails.Emails()) != 1 {
		t.Fatalf("the platform sent %d emails", len(emails.Emails()))
	}
}
