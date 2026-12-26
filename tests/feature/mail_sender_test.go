package feature_test

import (
	"net/url"
	"testing"

	"go.laravel.com/mail"
	"go.laravel.com/mailtest"

	"app/actions"
	"app/internal/i18n"
	"app/internal/tenancy"
	"app/mails"
	"app/models"
	"app/modules/settings"
	"app/notifications"
	"app/tests"
)

func resetEmailTo(t *testing.T, emails *mailtest.Fake, email string) *mail.Email {
	t.Helper()
	for _, sent := range emails.Queued[mails.ResetPasswordEmail]() {
		if sent.Email.HasTo(email) {
			return sent.Email
		}
	}
	t.Fatalf("no reset email to %s", email)
	return nil
}

// queuedTitled is the queued email whose subject is subject: notices are
// queued, not sent while the request waits.
func queuedTitled(emails *mailtest.Fake, subject string) []*mail.Email {
	var out []*mail.Email
	for _, queued := range emails.QueuedEmails() {
		if queued.Subject == subject {
			out = append(out, queued.Email)
		}
	}
	return out
}

func TestWorkspaceEmailComesFromItsNameAndRepliesToItsSupportEmail(t *testing.T) {
	t.Parallel()
	client, user := seeded(t, "demo@example.com")
	emails := mailtest.New(client)
	if err := settings.PutMany(client.Context(), map[string]string{
		settings.KeySiteName:     "Acme Console",
		settings.KeySupportEmail: "help@acme.test",
	}); err != nil {
		t.Fatal(err)
	}

	client.Post("/forgot-password", url.Values{"email": {user.Email}}).AssertRedirect("/")
	if err := actions.NotifyUser(client.Context(), user.ID, notifications.Notice{Type: "welcome", Title: i18n.Literal("Welcome"), Body: i18n.Literal("Your account is ready.")}); err != nil {
		t.Fatal(err)
	}

	reset := resetEmailTo(t, emails, user.Email)
	notice := queuedTitled(emails, "Welcome")
	if len(notice) != 1 {
		t.Fatalf("sent %d notification emails", len(notice))
	}
	for _, email := range []*mail.Email{reset, notice[0]} {
		if email.From.Name != "Acme Console" || email.From.Email != "hello@example.com" {
			t.Errorf("%s from %+v", email.Subject, email.From)
		}
		if len(email.ReplyTo) != 1 || email.ReplyTo[0].Email != "help@acme.test" {
			t.Errorf("%s replies to %+v", email.Subject, email.ReplyTo)
		}
	}
}

func TestEmailKeepsTheDefaultSenderWithoutWorkspaceSettings(t *testing.T) {
	t.Parallel()
	client, user := seeded(t, "demo@example.com")
	emails := mailtest.New(client)
	if err := settings.PutMany(client.Context(), map[string]string{
		settings.KeySiteName:     "",
		settings.KeySupportEmail: "",
	}); err != nil {
		t.Fatal(err)
	}

	client.Post("/forgot-password", url.Values{"email": {user.Email}}).AssertRedirect("/")

	reset := resetEmailTo(t, emails, user.Email)
	if reset.From.Name != "Laravel Go Admin" || len(reset.ReplyTo) != 0 {
		t.Fatalf("from %+v, reply to %+v", reset.From, reset.ReplyTo)
	}
}

func TestOnlyTenantEmailCarriesTheTenantsName(t *testing.T) {
	t.Parallel()
	client := tests.New(t, tenancyOn, tenantStorage(t))
	emails := mailtest.New(client)
	client.Command("admin:create --name Ops --email ops@example.com --password OpsSecret1").AssertSuccessful()
	tenant := provisionAcme(t, client)
	acmeCtx, err := tenancy.Enter(client.Context(), tenant)
	if err != nil {
		t.Fatal(err)
	}
	// Until it sets a site name, a workspace goes by its tenant's name.
	client.Get(acmeURL+"/login").AssertProp("name", tenant.Name).AssertTitle(tenant.Name)
	if from := mails.SenderFor(acmeCtx).From; from.Name != tenant.Name {
		t.Errorf("an unnamed workspace's email is from %+v", from)
	}
	if err := settings.PutMany(acmeCtx, map[string]string{settings.KeySiteName: "Acme Brand"}); err != nil {
		t.Fatal(err)
	}

	client.Post(acmeURL+"/forgot-password", url.Values{"email": {"owner@acme.test"}})
	client.Post(platformURL+"/forgot-password", url.Values{"email": {"ops@example.com"}})
	err = actions.NotifyUsersWith(tenancy.Platform(acmeCtx), "platform.tenants.manage", notifications.Notice{Type: models.NotifyPlanEnding, Title: i18n.Literal("Plan ending soon"), Body: i18n.Literal("Acme's plan ends soon.")})
	if err != nil {
		t.Fatal(err)
	}

	if from := resetEmailTo(t, emails, "owner@acme.test").From; from.Name != "Acme Brand" {
		t.Errorf("acme's email is from %+v", from)
	}
	if from := resetEmailTo(t, emails, "ops@example.com").From; from.Name != "Laravel Go Admin" {
		t.Errorf("the platform's email is from %+v", from)
	}
	alerts := queuedTitled(emails, "Plan ending soon")
	for _, email := range alerts {
		if email.From.Name == "Acme Brand" {
			t.Errorf("a platform alert to %v is from acme", email.To)
		}
	}
	if len(alerts) == 0 {
		t.Fatal("no platform alert was sent")
	}
}
