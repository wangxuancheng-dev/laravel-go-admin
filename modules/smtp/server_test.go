package smtp_test

import (
	"context"
	"encoding/json"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"

	"plugins/smtp/smtptest"

	"app/internal/features"
	"app/internal/tenancy"
	"app/mails"
	"app/modules/settings"
	"app/modules/smtp"
	"app/tests"
)

var privateMailServers = laraveltest.Env(map[string]string{"WORKSPACE_MAIL_PRIVATE_SERVERS": "true"})

func serverForm(host, port, encryption, username, password, from string) url.Values {
	values := url.Values{
		"servers[0][host]":         {host},
		"servers[0][port]":         {port},
		"servers[0][encryption]":   {encryption},
		"servers[0][from_address]": {from},
		"servers[0][enabled]":      {"true"},
	}
	if username != "" {
		values.Set("servers[0][username]", username)
	}
	if password != "" {
		values.Set("servers[0][password]", password)
	}
	return values
}

// useMailServer saves a workspace server at port on this machine. It skips
// the form, which requires TLS that smtptest doesn't speak.
func useMailServer(t *testing.T, ctx context.Context, port int) {
	t.Helper()
	useMailServers(t, ctx, port)
}

func useMailServers(t *testing.T, ctx context.Context, ports ...int) {
	t.Helper()
	servers := make([]map[string]any, 0, len(ports))
	for _, port := range ports {
		servers = append(servers, map[string]any{
			"host":         "127.0.0.1",
			"port":         port,
			"encryption":   "none",
			"from_address": "news@acme.test",
			"enabled":      true,
			"username":     "",
			"password":     "",
			"from_name":    "",
			"last_error":   "",
		})
	}
	raw, err := json.Marshal(servers)
	if err != nil {
		t.Fatal(err)
	}
	if err := settings.Put(ctx, smtp.KeyServers, string(raw)); err != nil {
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
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")

	client.ActingAs(&admin).Put("/admin/settings/mail-server", serverForm(
		"smtp.acme.test", "587", "starttls", "mailer", "hunter2", "News@Acme.test",
	)).AssertRedirect("/admin/settings")

	client.AssertDatabaseHas("settings", db.Values{"key": smtp.KeyServers})
	client.AssertDatabaseMissing("settings", db.Values{"key": smtp.KeyPassword, "value": "hunter2"})
	page := client.ActingAs(&admin).Get("/admin/settings").AssertOK()
	section := tests.Section(t, page, "smtp")
	servers := section["servers"].([]any)
	if len(servers) != 1 {
		t.Fatalf("servers = %v", servers)
	}
	server := servers[0].(map[string]any)
	if server["host"] != "smtp.acme.test" || server["has_password"] != true {
		t.Fatalf("server = %v", server)
	}
	if strings.Contains(page.Body, "hunter2") {
		t.Fatal("the settings page shows the password")
	}

	client.ActingAs(&admin).Put("/admin/settings/mail-server", url.Values{}).AssertRedirect("/admin/settings")
	if _, ok, _ := smtp.LoadServer(client.Context()); ok {
		t.Fatal("an empty host should turn the server off")
	}
}

func TestTheMailServerFormRefusesUnsafeSettings(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")

	client.ActingAs(&admin).Put("/admin/settings/mail-server", serverForm(
		"http://10.0.0.1/", "6379", "none", "", "", "x",
	)).AssertInvalid("servers.0.host", "servers.0.port", "servers.0.encryption", "servers.0.from_address")
}

func TestLocalInstallSavesAPlaintextMailpitServer(t *testing.T) {
	t.Parallel()
	local := laraveltest.Env(map[string]string{"APP_ENV": "local"})
	client, admin := tests.Seeded(t, "admin@example.com", privateMailServers, local)

	client.ActingAs(&admin).Put("/admin/settings/mail-server", serverForm(
		"127.0.0.1", "1025", "none", "", "", "hello@example.com",
	)).AssertRedirect("/admin/settings")

	page := client.ActingAs(&admin).Get("/admin/settings").AssertOK()
	section := tests.Section(t, page, "smtp")
	if section["plaintext_allowed"] != true {
		t.Fatalf("plaintext_allowed = %v", section["plaintext_allowed"])
	}
	if _, ok, _ := smtp.LoadServer(client.Context()); !ok {
		t.Fatal("the local Mailpit server wasn't saved")
	}
}

func TestTenantOnCustomMailSavesAPlaintextServerLocally(t *testing.T) {
	t.Parallel()
	local := laraveltest.Env(map[string]string{"APP_ENV": "local"})
	client, _ := tests.Seeded(t, "admin@example.com", tests.TenancyOn, tests.TenantStorage(t), privateMailServers, local)
	tenant := tests.ProvisionAcme(t, client)
	owner := tests.AcmeOwner(t, client)
	tests.OnPlan(t, client, &tenant, "enterprise")

	owner.Put(tests.AcmeURL+"/admin/settings/mail-server", serverForm(
		"127.0.0.1", "1025", "none", "", "", "news@acme.test",
	)).AssertRedirect(tests.AcmeURL + "/admin/settings")

	section := tests.Section(t, owner.Get(tests.AcmeURL+"/admin/settings").AssertOK(), "smtp")
	if section["plaintext_allowed"] != true {
		t.Fatalf("plaintext_allowed = %v", section["plaintext_allowed"])
	}
}

func TestOutsideLocalPlaintextMailIsRefused(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com", privateMailServers)

	client.ActingAs(&admin).Put("/admin/settings/mail-server", serverForm(
		"127.0.0.1", "1025", "none", "", "", "hello@example.com",
	)).AssertInvalid("servers.0.port", "servers.0.encryption")
}

func TestOnlyPlansWithCustomMailOfferTheMailServer(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com", tests.TenancyOn, tests.TenantStorage(t))
	tenant := tests.ProvisionAcme(t, client)
	owner := tests.AcmeOwner(t, client)
	form := serverForm("smtp.acme.test", "587", "starttls", "", "", "news@acme.test")

	tests.OnPlan(t, client, &tenant, "pro")
	if _, ok := tests.FindSection(owner.Get(tests.AcmeURL+"/admin/settings").AssertOK(), "smtp"); ok {
		t.Fatal("a plan without custom mail shows the mail server")
	}
	owner.Put(tests.AcmeURL+"/admin/settings/mail-server", form).AssertForbidden()

	tests.OnPlan(t, client, &tenant, "enterprise")
	owner.Put(tests.AcmeURL+"/admin/settings/mail-server", form).AssertRedirect(tests.AcmeURL + "/admin/settings")
}

func TestWorkspaceEmailIsQueuedThroughTheWorkspaceMailer(t *testing.T) {
	t.Parallel()
	client, user := tests.Seeded(t, "demo@example.com")
	emails := mailtest.New(client)

	client.Post("/forgot-password", url.Values{"email": {user.Email}}).AssertRedirect("/")

	queued := emails.Queued[mails.ResetPasswordEmail]()
	if len(queued) != 1 || queued[0].Mailer != mails.WorkspaceMailer {
		t.Fatalf("queued %+v", queued)
	}
}

func TestTheWorkspaceServerDeliversItsEmail(t *testing.T) {
	t.Parallel()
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

func TestWorkspacePoolFailsOverToTheNextServer(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "demo@example.com", privateMailServers)
	bad := smtptest.New(t)
	bad.RejectRecipients = true
	good := smtptest.New(t)
	useMailServers(t, client.Context(), bad.Port(), good.Port())

	email := renderTo(t, client.Context(), "ada@example.com", mail.Message{Subject: "Hello", Text: "Hi"})
	if err := (mails.Workspace{}).Send(client.Context(), email); err != nil {
		t.Fatal(err)
	}
	if good.Last().Data == "" {
		t.Fatal("the second server should have accepted the email")
	}
}

func TestWorkspacePoolDedupesMatchingServers(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")

	values := url.Values{
		"servers[0][host]": {"smtp.acme.test"}, "servers[0][port]": {"587"}, "servers[0][encryption]": {"starttls"},
		"servers[0][username]": {"mailer"}, "servers[0][from_address]": {"a@acme.test"}, "servers[0][enabled]": {"true"},
		"servers[1][host]": {"SMTP.acme.test"}, "servers[1][port]": {"587"}, "servers[1][encryption]": {"starttls"},
		"servers[1][username]": {"Mailer"}, "servers[1][from_address]": {"b@acme.test"}, "servers[1][enabled]": {"true"},
	}
	client.ActingAs(&admin).Put("/admin/settings/mail-server", values).AssertRedirect("/admin/settings")

	page := client.ActingAs(&admin).Get("/admin/settings").AssertOK()
	servers := tests.Section(t, page, "smtp")["servers"].([]any)
	if len(servers) != 1 {
		t.Fatalf("deduped servers = %v", servers)
	}
}

func TestAWorkspaceServerOnAPrivateAddressIsRefusedByDefault(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
	client, _ := tests.Seeded(t, "demo@example.com", privateMailServers)
	emails := mailtest.New(client)
	useMailServer(t, client.Context(), closedPort(t))

	reset := renderTo(t, client.Context(), "ada@example.com", mails.ResetPassword(client.Context(), "https://example.com/reset", 60))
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
	t.Parallel()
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

func TestLegacySingleServerSettingsStillLoad(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "demo@example.com", privateMailServers)
	server := smtptest.New(t)
	err := settings.PutMany(client.Context(), map[string]string{
		smtp.KeyHost:        "127.0.0.1",
		smtp.KeyPort:        strconv.Itoa(server.Port()),
		smtp.KeyEncryption:  "none",
		smtp.KeyFromAddress: "news@acme.test",
	})
	if err != nil {
		t.Fatal(err)
	}

	email := renderTo(t, client.Context(), "ada@example.com", mail.Message{Subject: "Hello", Text: "Hi"})
	if err := (mails.Workspace{}).Send(client.Context(), email); err != nil {
		t.Fatal(err)
	}
	if server.Last().Data == "" {
		t.Fatal("legacy settings should still deliver")
	}
}

// A settings manager could otherwise read every password reset link through
// a mail server of their own.
func TestOnlySecurityManagersChangeTheMailServer(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com")
	manager := tests.UserWith(t, client, "manager@example.com", "settings.view", "settings.manage")

	client.ActingAs(&manager).Put("/admin/settings/mail-server", serverForm(
		"smtp.evil.test", "587", "starttls", "", "", "x@evil.test",
	)).AssertForbidden()
}

func TestOnlyEnterprisePlansIncludeCustomMailByDefault(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com")
	features.Invalidate(client.Context())
	features.EnsureLoaded(client.Context())

	for plan, want := range map[string]bool{"free": false, "pro": false, "enterprise": true} {
		if got := slices.Contains(features.FeaturesFor(client.Context(), plan), smtp.CustomMail); got != want {
			t.Errorf("plan %s includes custom_mail: %v, want %v", plan, got, want)
		}
	}
}

func TestPlatformSettingsOfferMailServersWithoutAPlanGate(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com", tests.TenancyOn, tests.TenantStorage(t))
	tests.ProvisionAcme(t, client)

	page := client.ActingAs(&admin).Get(tests.PlatformURL + "/platform/settings").AssertOK()
	section := tests.Section(t, page, "smtp")
	if _, ok := section["servers"]; !ok {
		t.Fatalf("platform settings missing mail servers: %v", section)
	}

	client.ActingAs(&admin).Put(tests.PlatformURL+"/platform/settings/mail-server", serverForm(
		"smtp.platform.test", "587", "starttls", "", "", "ops@platform.test",
	)).AssertRedirect(tests.PlatformURL + "/platform/settings")
}

func TestPlatformConfiguredSMTPIsUsedBeforeEnvMailer(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com", tests.TenancyOn, tests.TenantStorage(t), privateMailServers)
	tests.ProvisionAcme(t, client)
	emails := mailtest.New(client)
	server := smtptest.New(t)
	platform := tenancy.Platform(client.Context())
	useMailServer(t, platform, server.Port())

	email := renderTo(t, platform, "ada@example.com", mail.Message{Subject: "Hello", Text: "Hi"})
	if err := (mails.Platform{}).Send(platform, email); err != nil {
		t.Fatal(err)
	}
	if server.Last().Data == "" {
		t.Fatal("platform Settings SMTP should send before the env mailer")
	}
	if len(emails.Emails()) != 0 {
		t.Fatal("env mailer should not run when Settings SMTP is configured")
	}
}
