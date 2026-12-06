package settings

import (
	"context"
	"strconv"
	"strings"

	"go.laravel.com/crypt"
	"go.laravel.com/inertia"
	"go.laravel.com/mail"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authz"
	"app/oplog"
	"app/services"
	"plugins/smtp"
)

const (
	KeyMailHost        = "mail_host"
	KeyMailPort        = "mail_port"
	KeyMailEncryption  = "mail_encryption"
	KeyMailUsername    = "mail_username"
	KeyMailPassword    = "mail_password" // encrypted with APP_KEY
	KeyMailFromAddress = "mail_from_address"
	KeyMailFromName    = "mail_from_name"
	// KeyMailLastError is the last delivery error, or empty after a success.
	KeyMailLastError = "mail_last_error"
)

// MailServer is the workspace's own SMTP server. Its email goes there instead
// of through the platform's mailer while the plan includes custom mail.
type MailServer struct {
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Encryption  string `json:"encryption"`
	Username    string `json:"username"`
	HasPassword bool   `json:"has_password"`
	FromAddress string `json:"from_address"`
	FromName    string `json:"from_name"`
	LastError   string `json:"last_error"`

	password string
}

// LoadMailServer returns the workspace's server; ok is false when it has none.
func LoadMailServer(ctx context.Context) (server MailServer, ok bool, err error) {
	values, err := Map(ctx)
	if err != nil {
		return MailServer{}, false, err
	}
	server = MailServer{
		Host:        values[KeyMailHost],
		Port:        587,
		Encryption:  values[KeyMailEncryption],
		Username:    values[KeyMailUsername],
		HasPassword: values[KeyMailPassword] != "",
		FromAddress: values[KeyMailFromAddress],
		FromName:    values[KeyMailFromName],
		LastError:   values[KeyMailLastError],
	}
	if port, err := strconv.Atoi(values[KeyMailPort]); err == nil {
		server.Port = port
	}
	if server.Encryption == "" {
		server.Encryption = string(smtp.StartTLS)
	}
	if server.Host == "" {
		return server, false, nil
	}
	if server.HasPassword {
		if server.password, err = crypt.DecryptString(ctx, values[KeyMailPassword]); err != nil {
			return MailServer{}, false, err
		}
	}
	return server, true, nil
}

// Transport sends through the server. Only an install that allows it
// (WORKSPACE_MAIL_PRIVATE_SERVERS) lets the server be on a private address.
func (s MailServer) Transport(ctx context.Context) *smtp.Transport {
	return &smtp.Transport{
		Host:       s.Host,
		Port:       s.Port,
		Username:   s.Username,
		Password:   s.password,
		Encryption: smtp.Encryption(s.Encryption),
		PublicOnly: !services.From(ctx).PrivateMailServers(),
	}
}

// From is the sender of the server's email: its address, under its own name
// or else fallback, the name the email was rendered with.
func (s MailServer) From(fallback string) mail.Address {
	name := s.FromName
	if name == "" {
		name = fallback
	}
	return mail.Address{Name: name, Email: s.FromAddress}
}

// RecordMailError keeps the outcome of the last delivery for the settings page.
func RecordMailError(ctx context.Context, sendErr error) error {
	message := ""
	if sendErr != nil {
		message = sendErr.Error()
		if len(message) > 500 {
			message = message[:500]
		}
	}
	current, err := Get(ctx, KeyMailLastError, "")
	if err != nil || current == message {
		return err
	}
	return Put(ctx, KeyMailLastError, message)
}

// MailServerForm leaves the saved password alone when Password is empty. An
// empty Host turns the workspace's server off.
type MailServerForm struct {
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Encryption  string `json:"encryption"`
	Username    string `json:"username"`
	Password    string `json:"password"`
	FromAddress string `json:"from_address" transform:"lowercase"`
	FromName    string `json:"from_name"`
}

func (f *MailServerForm) Rules() validation.Rules {
	if f.Host == "" {
		return validation.For(f)
	}
	return validation.For(f,
		rule.Field(&f.Host, rule.Max(253), rule.Func(hostName)),
		rule.Field(&f.Port, rule.Required, rule.In(smtp.Ports...)),
		rule.Field(&f.Encryption, rule.Required, rule.In(string(smtp.TLS), string(smtp.StartTLS))),
		rule.Field(&f.Username, rule.Max(200)),
		rule.Field(&f.Password, rule.Max(500)),
		rule.Field(&f.FromAddress, rule.Required, rule.Email, rule.Max(150)),
		rule.Field(&f.FromName, rule.Max(100)),
	)
}

func hostName(_ context.Context, field validation.Field) error {
	host := field.String()
	if strings.ContainsAny(host, " /:@?#[]") {
		return field.Fail("Enter the server's host name only, such as smtp.example.com.")
	}
	return nil
}

func saveMailServer(ctx context.Context, form *MailServerForm) error {
	if form.Host == "" {
		return PutMany(ctx, map[string]string{
			KeyMailHost: "", KeyMailPort: "", KeyMailEncryption: "", KeyMailUsername: "",
			KeyMailPassword: "", KeyMailFromAddress: "", KeyMailFromName: "", KeyMailLastError: "",
		})
	}
	values := map[string]string{
		KeyMailHost:        form.Host,
		KeyMailPort:        strconv.Itoa(form.Port),
		KeyMailEncryption:  form.Encryption,
		KeyMailUsername:    form.Username,
		KeyMailFromAddress: form.FromAddress,
		KeyMailFromName:    form.FromName,
		KeyMailLastError:   "",
	}
	if form.Username == "" {
		values[KeyMailPassword] = ""
	} else if form.Password != "" {
		sealed, err := crypt.EncryptString(ctx, form.Password)
		if err != nil {
			return err
		}
		values[KeyMailPassword] = sealed
	}
	return PutMany(ctx, values)
}

func UpdateMailServer(r *web.Request) *web.Response {
	form, err := r.Validate[MailServerForm]()
	if err != nil {
		return web.Fail(err)
	}
	before, _, err := LoadMailServer(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := saveMailServer(r, &form); err != nil {
		return web.Fail(err)
	}
	after, _, err := LoadMailServer(r)
	if err != nil {
		return web.Fail(err)
	}
	oplog.SetChanges(r, mailServerChanges(before), mailServerChanges(after))
	inertia.Flash(r, "status", "Mail server saved.")
	return web.RedirectRoute("settings.edit")
}

// StoreMailServerTest sends a test email to the signed-in user through the
// saved server alone, never the platform's, so its error is the server's.
func StoreMailServerTest(r *web.Request) *web.Response {
	server, ok, err := LoadMailServer(r)
	if err != nil {
		return web.Fail(err)
	}
	if !ok {
		inertia.Flash(r, "error", "Save a mail server first.")
		return web.RedirectRoute("settings.edit")
	}
	user := authz.User(r)
	site, _ := Get(r, KeySiteName, "")
	email, err := mail.To(user).Render(r, mail.Message{
		Subject: "Test email",
		Text:    "Your workspace can send email through " + server.Host + ".",
	})
	if err != nil {
		return web.Fail(err)
	}
	email.From = server.From(site)

	sendErr := server.Transport(r).Send(r, email)
	if err := RecordMailError(r, sendErr); err != nil {
		return web.Fail(err)
	}
	if sendErr != nil {
		inertia.Flash(r, "error", "The mail server refused the test email: "+sendErr.Error())
		return web.RedirectRoute("settings.edit")
	}
	inertia.Flash(r, "status", "Test email sent to "+user.Email+".")
	return web.RedirectRoute("settings.edit")
}

func mailServerChanges(s MailServer) map[string]any {
	return map[string]any{
		KeyMailHost: s.Host, KeyMailPort: s.Port, KeyMailEncryption: s.Encryption, KeyMailUsername: s.Username,
		KeyMailFromAddress: s.FromAddress, KeyMailFromName: s.FromName, "mail_password_set": s.HasPassword,
	}
}
