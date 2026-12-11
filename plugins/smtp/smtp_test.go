package smtp_test

import (
	"errors"
	"net/netip"
	"strconv"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"

	"plugins/smtp"
	"plugins/smtp/smtptest"
)

func render(t *testing.T) (*laraveltest.Client, *mail.Email) {
	t.Helper()
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{smtp.New()}})
	email, err := mail.To(mail.Addr("ada@example.com")).Render(client.Context(), mail.Message{
		From:    mail.Addr("app@example.com", "Acme"),
		BCC:     []mail.Address{mail.Addr("audit@example.com")},
		Subject: "Hello",
		Text:    "Hi Ada",
	})
	if err != nil {
		t.Fatal(err)
	}

	return client, email
}

func TestDeliversToEveryRecipient(t *testing.T) {
	s := smtptest.New(t)
	client, email := render(t)
	transport := &smtp.Transport{Host: "127.0.0.1", Port: s.Port(), Username: "u", Password: "p", Encryption: smtp.None}

	if err := transport.Send(client.Context(), email); err != nil {
		t.Fatal(err)
	}

	got := s.Last()
	if got.Auth != "\x00u\x00p" || !strings.Contains(got.From, "app@example.com") || len(got.Recipients) != 2 {
		t.Errorf("auth %q, from %q, recipients %v", got.Auth, got.From, got.Recipients)
	}
	if !strings.Contains(got.Data, "Subject: Hello") || !strings.Contains(got.Data, "Hi Ada") {
		t.Errorf("data = %q", got.Data)
	}
	if strings.Contains(got.Data, "audit@example.com") {
		t.Error("the Bcc address is in the message")
	}
}

func TestARejectedRecipientFailsTheSend(t *testing.T) {
	s := smtptest.New(t)
	s.RejectRecipients = true
	client, email := render(t)

	err := (&smtp.Transport{Host: "127.0.0.1", Port: s.Port(), Encryption: smtp.None}).Send(client.Context(), email)

	if err == nil || !strings.Contains(err.Error(), "refused ada@example.com") {
		t.Fatalf("err = %v", err)
	}
}

func TestRefusesToSendThePasswordUnencrypted(t *testing.T) {
	s := smtptest.New(t)
	client, email := render(t)

	err := (&smtp.Transport{Host: "127.0.0.1", Port: s.Port(), Username: "u", Password: "p", Encryption: smtp.StartTLS}).Send(client.Context(), email)

	if err == nil || !strings.Contains(err.Error(), "STARTTLS") {
		t.Fatalf("err = %v", err)
	}
	if s.Last().Auth != "" {
		t.Fatal("the password was sent")
	}
}

func TestPublicOnlyRefusesPrivateServersAndPorts(t *testing.T) {
	s := smtptest.New(t)
	client, email := render(t)

	err := (&smtp.Transport{Host: "127.0.0.1", Port: 587, Encryption: smtp.None, PublicOnly: true}).Send(client.Context(), email)
	if !errors.Is(err, smtp.ErrPrivateAddress) {
		t.Errorf("private: err = %v", err)
	}
	err = (&smtp.Transport{Host: "127.0.0.1", Port: s.Port(), Encryption: smtp.None, PublicOnly: true}).Send(client.Context(), email)
	if err == nil || !strings.Contains(err.Error(), "port "+strconv.Itoa(s.Port())) {
		t.Errorf("port: err = %v", err)
	}
}

func TestPublic(t *testing.T) {
	for ip, want := range map[string]bool{
		"8.8.8.8": true, "2001:4860:4860::8888": true,
		"127.0.0.1": false, "10.1.2.3": false, "192.168.1.1": false, "172.16.0.1": false,
		"169.254.169.254": false, "100.64.0.1": false, "::1": false, "fd00::1": false, "0.0.0.0": false,
		"::ffff:10.0.0.1": false,
	} {
		if got := smtp.Public(netip.MustParseAddr(ip)); got != want {
			t.Errorf("Public(%s) = %v, want %v", ip, got, want)
		}
	}
}

func TestAnUnknownEncryptionStopsTheApplication(t *testing.T) {
	_, err := laravel.New(laravel.Options{
		Packages: []laravel.Package{smtp.New(func(t *smtp.Transport) { t.Encryption = "ssl3" })},
	})
	if err == nil || !strings.Contains(err.Error(), "SMTP_ENCRYPTION") {
		t.Fatalf("err = %v", err)
	}
}

func TestCheckLogsInWithoutSending(t *testing.T) {
	s := smtptest.New(t)
	client, _ := render(t)
	transport := &smtp.Transport{Host: "127.0.0.1", Port: s.Port(), Username: "u", Password: "p", Encryption: smtp.None}

	if err := transport.Check(client.Context()); err != nil {
		t.Fatal(err)
	}
	if got := s.Last(); got.Auth != "\x00u\x00p" || got.Data != "" {
		t.Errorf("auth %q, data %q: want a login and no message", got.Auth, got.Data)
	}
}

func TestCheckReportsAServerThatIsDown(t *testing.T) {
	s := smtptest.New(t)
	port := s.Port()
	s.Close()
	client, _ := render(t)

	err := (&smtp.Transport{Host: "127.0.0.1", Port: port, Encryption: smtp.None}).Check(client.Context())
	if err == nil || !strings.Contains(err.Error(), "can't connect") {
		t.Fatalf("err = %v, want a connection failure", err)
	}
}
