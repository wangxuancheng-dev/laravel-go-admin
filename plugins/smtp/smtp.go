// Package smtp delivers a Laravel for Go application's email through an SMTP
// server. Install it by listing it in the application's options:
//
//	laravel.Options{
//		Packages: []laravel.Package{smtp.New()},
//	}
//
// It registers the "smtp" mailer, which MAIL_MAILER=smtp selects, configured
// by SMTP_HOST, SMTP_PORT, SMTP_USERNAME, SMTP_PASSWORD and SMTP_ENCRYPTION.
// Code that sends through a server someone else chose, such as a workspace's
// own, builds a Transport with PublicOnly set.
package smtp

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/smtp"
	"slices"
	"strconv"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/mail"
)

// Encryption is how the connection is secured: TLS from the first byte
// (usually port 465), STARTTLS after connecting (usually 587), or none, for a
// relay on a trusted network only.
type Encryption string

const (
	TLS      Encryption = "tls"
	StartTLS Encryption = "starttls"
	None     Encryption = "none"
)

// Ports a PublicOnly transport may connect to.
var Ports = []int{25, 465, 587, 2525}

// Transport sends email to one SMTP server.
type Transport struct {
	Host       string
	Port       int
	Username   string
	Password   string
	Encryption Encryption
	// PublicOnly refuses servers on private, loopback and link-local
	// addresses and ports outside Ports, checked on the address actually
	// dialed, so a server typed into a settings page can't reach the
	// application's own network.
	PublicOnly bool
	// Timeout bounds the whole delivery; zero means 30 seconds.
	Timeout time.Duration
}

// Package is the installable package.
type Package struct {
	configure []func(t *Transport)
}

// New returns the package. Each configure function runs after the
// environment is read.
func New(configure ...func(t *Transport)) *Package {
	return &Package{configure: configure}
}

// Register adds the "smtp" mailer. It fails on an unknown SMTP_ENCRYPTION.
func (p *Package) Register(app *laravel.Registrar) error {
	transport, err := p.transport(app.Env())
	if err != nil {
		return err
	}
	app.Mailer("smtp", transport)

	return nil
}

func (p *Package) transport(env *config.Env) (*Transport, error) {
	t := &Transport{
		Host:       env.String("SMTP_HOST", ""),
		Port:       env.Int("SMTP_PORT", 587),
		Username:   env.String("SMTP_USERNAME", ""),
		Password:   env.String("SMTP_PASSWORD", ""),
		Encryption: Encryption(strings.ToLower(env.String("SMTP_ENCRYPTION", string(StartTLS)))),
	}
	for _, configure := range p.configure {
		configure(t)
	}
	if !t.Encryption.Valid() {
		return nil, fmt.Errorf("smtp: SMTP_ENCRYPTION is %q: use tls, starttls or none", t.Encryption)
	}

	return t, nil
}

// Valid reports whether e is one of TLS, StartTLS and None.
func (e Encryption) Valid() bool {
	return e == TLS || e == StartTLS || e == None
}

// ErrPrivateAddress refuses a PublicOnly delivery to a private server.
var ErrPrivateAddress = errors.New("smtp: the server is on a private address")

// Send delivers email, already rendered, to every recipient.
func (t *Transport) Send(ctx context.Context, email *mail.Email) error {
	if err := t.validate(); err != nil {
		return err
	}
	message, err := email.MIME(ctx)
	if err != nil {
		return err
	}
	var recipients []string
	for _, list := range [][]mail.Address{email.To, email.CC, email.BCC} {
		for _, address := range list {
			recipients = append(recipients, address.Email)
		}
	}

	ctx, cancel := context.WithTimeout(ctx, t.timeout())
	defer cancel()

	conn, err := t.dial(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}

	return t.deliver(conn, email.From.Email, recipients, message)
}

// Check connects, negotiates TLS and logs in, then disconnects without sending
// mail, so a saved server can be tested without emailing anyone. ctx bounds it.
func (t *Transport) Check(ctx context.Context) error {
	if err := t.validate(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, t.timeout())
	defer cancel()

	conn, err := t.dial(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}

	client, err := t.login(conn)
	if err != nil {
		return err
	}
	defer client.Close()

	return client.Quit()
}

func (t *Transport) validate() error {
	if t.Host == "" {
		return errors.New("smtp: no server: set SMTP_HOST")
	}
	if t.PublicOnly && !slices.Contains(Ports, t.Port) {
		return fmt.Errorf("smtp: port %d isn't allowed: use one of %v", t.Port, Ports)
	}
	return nil
}

func (t *Transport) timeout() time.Duration {
	if t.Timeout == 0 {
		return 30 * time.Second
	}
	return t.Timeout
}

func (t *Transport) dial(ctx context.Context) (net.Conn, error) {
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", t.Host)
	if err != nil {
		return nil, fmt.Errorf("smtp: can't find %s: %w", t.Host, err)
	}
	if t.PublicOnly {
		ips = slices.DeleteFunc(ips, func(ip netip.Addr) bool { return !Public(ip) })
		if len(ips) == 0 {
			return nil, ErrPrivateAddress
		}
	}

	address := net.JoinHostPort(ips[0].Unmap().String(), strconv.Itoa(t.Port))
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, fmt.Errorf("smtp: can't connect to %s: %w", t.Host, err)
	}
	if t.Encryption == TLS {
		conn = tls.Client(conn, &tls.Config{ServerName: t.Host, MinVersion: tls.VersionTLS12})
	}

	return conn, nil
}

func (t *Transport) deliver(conn net.Conn, from string, recipients []string, message []byte) error {
	client, err := t.login(conn)
	if err != nil {
		return err
	}
	defer client.Close()

	if err := client.Mail(from); err != nil {
		return fmt.Errorf("smtp: %s refused the sender: %w", t.Host, err)
	}
	for _, to := range recipients {
		if err := client.Rcpt(to); err != nil {
			return fmt.Errorf("smtp: %s refused %s: %w", t.Host, to, err)
		}
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(message); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("smtp: %s refused the message: %w", t.Host, err)
	}

	return client.Quit()
}

// login greets the server, upgrades the connection when configured and logs
// in. The caller closes the client it gets back.
func (t *Transport) login(conn net.Conn) (*smtp.Client, error) {
	client, err := smtp.NewClient(conn, t.Host)
	if err != nil {
		return nil, fmt.Errorf("smtp: %s didn't greet: %w", t.Host, err)
	}
	if err := t.secure(client); err != nil {
		client.Close()
		return nil, err
	}
	if t.Username != "" {
		if err := client.Auth(plainAuth{username: t.Username, password: t.Password, host: t.Host, encrypted: t.Encryption != None}); err != nil {
			client.Close()
			return nil, fmt.Errorf("smtp: %s refused the login: %w", t.Host, err)
		}
	}

	return client, nil
}

func (t *Transport) secure(client *smtp.Client) error {
	if t.Encryption != StartTLS {
		return nil
	}
	if ok, _ := client.Extension("STARTTLS"); !ok {
		return fmt.Errorf("smtp: %s doesn't offer STARTTLS", t.Host)
	}
	if err := client.StartTLS(&tls.Config{ServerName: t.Host, MinVersion: tls.VersionTLS12}); err != nil {
		return fmt.Errorf("smtp: STARTTLS with %s failed: %w", t.Host, err)
	}

	return nil
}

// Public reports whether ip is a public unicast address.
func Public(ip netip.Addr) bool {
	ip = ip.Unmap()

	return ip.IsGlobalUnicast() && !ip.IsPrivate() && !ip.IsLoopback() && !ip.IsLinkLocalUnicast() &&
		!netip.MustParsePrefix("100.64.0.0/10").Contains(ip)
}

// plainAuth is AUTH PLAIN. Go's smtp.PlainAuth refuses an unencrypted
// connection to any host but localhost; this one refuses it outright, unless
// the transport was configured with no encryption on purpose...
type plainAuth struct {
	username, password, host string
	encrypted                bool
}

func (a plainAuth) Start(server *smtp.ServerInfo) (string, []byte, error) {
	if !server.TLS && a.encrypted {
		return "", nil, errors.New("smtp: refusing to send the password over an unencrypted connection")
	}
	if server.Name != a.host {
		return "", nil, errors.New("smtp: wrong host name")
	}

	return "PLAIN", []byte("\x00" + a.username + "\x00" + a.password), nil
}

func (a plainAuth) Next(_ []byte, more bool) ([]byte, error) {
	if more {
		return nil, errors.New("smtp: unexpected server challenge")
	}

	return nil, nil
}
