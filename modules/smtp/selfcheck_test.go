package smtp_test

import (
	"strings"
	"testing"

	"app/internal/tenancy"
	"app/modules/smtp"
	"app/tests"
	"plugins/smtp/smtptest"
)

func TestPlatformCheckLogsInToEachPlatformServerWithoutSending(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com", tests.TenancyOn, tests.TenantStorage(t), privateMailServers)
	tests.ProvisionAcme(t, client)
	server := smtptest.New(t)
	platform := tenancy.Platform(client.Context())
	useMailServer(t, platform, server.Port())

	note, err := smtp.PlatformCheck(platform)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(note.String(), "1 logged in") {
		t.Fatalf("note = %q", note)
	}
	if server.Last().Data != "" {
		t.Fatal("the check sent a message")
	}
}

func TestPlatformCheckReportsADownPlatformServer(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com", tests.TenancyOn, tests.TenantStorage(t), privateMailServers)
	tests.ProvisionAcme(t, client)
	platform := tenancy.Platform(client.Context())
	useMailServer(t, platform, closedPort(t))

	if _, err := smtp.PlatformCheck(platform); err == nil || !strings.Contains(err.Error(), "can't connect") {
		t.Fatalf("err = %v, want a connection failure", err)
	}
}
