package smtp

import (
	"context"
	"strconv"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/inertia"
	"go.laravel.com/mail"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/features"
	"app/internal/module"
	"app/modules/settings"
	"app/oplog"
	"app/services"
	smtpplugin "plugins/smtp"
)

const (
	KeyHost        = "mail_host"
	KeyPort        = "mail_port"
	KeyEncryption  = "mail_encryption"
	KeyUsername    = "mail_username"
	KeyPassword    = "mail_password" // encrypted with APP_KEY
	KeyFromAddress = "mail_from_address"
	KeyFromName    = "mail_from_name"
	// KeyLastError is the last delivery error, or empty after a success.
	KeyLastError = "mail_last_error"
)

// Server is the workspace's own SMTP server. Its email goes there instead
// of through the platform's mailer while the plan includes custom mail.
type Server struct {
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

// loadServer returns the workspace's server; ok is false when it has none.
func loadServer(ctx context.Context) (server Server, ok bool, err error) {
	values, err := settings.Map(ctx)
	if err != nil {
		return Server{}, false, err
	}
	server = Server{
		Host:        values[KeyHost],
		Port:        587,
		Encryption:  values[KeyEncryption],
		Username:    values[KeyUsername],
		HasPassword: values[KeyPassword] != "",
		FromAddress: values[KeyFromAddress],
		FromName:    values[KeyFromName],
		LastError:   values[KeyLastError],
	}
	if port, err := strconv.Atoi(values[KeyPort]); err == nil {
		server.Port = port
	}
	if server.Encryption == "" {
		server.Encryption = string(smtpplugin.StartTLS)
	}
	if server.Host == "" {
		return server, false, nil
	}
	if server.HasPassword {
		if server.password, err = crypt.DecryptString(ctx, values[KeyPassword]); err != nil {
			return Server{}, false, err
		}
	}
	return server, true, nil
}

// Transport sends through the server. Only an install that allows it
// (WORKSPACE_MAIL_PRIVATE_SERVERS) lets the server be on a private address.
func (s Server) Transport(ctx context.Context) *smtpplugin.Transport {
	return &smtpplugin.Transport{
		Host:       s.Host,
		Port:       s.Port,
		Username:   s.Username,
		Password:   s.password,
		Encryption: smtpplugin.Encryption(s.Encryption),
		PublicOnly: !services.From(ctx).PrivateMailServers(),
	}
}

// From is the sender of the server's email: its address, under its own name
// or else fallback, the name the email was rendered with.
func (s Server) From(fallback string) mail.Address {
	name := s.FromName
	if name == "" {
		name = fallback
	}
	return mail.Address{Name: name, Email: s.FromAddress}
}

// recordError keeps the outcome of the last delivery for the settings page.
func recordError(ctx context.Context, sendErr error) error {
	message := ""
	if sendErr != nil {
		message = sendErr.Error()
		if len(message) > 500 {
			message = message[:500]
		}
	}
	current, err := settings.Get(ctx, KeyLastError, "")
	if err != nil || current == message {
		return err
	}
	return settings.Put(ctx, KeyLastError, message)
}

// ServerForm leaves the saved password alone when Password is empty. An
// empty Host turns the workspace's server off.
type ServerForm struct {
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Encryption  string `json:"encryption"`
	Username    string `json:"username"`
	Password    string `json:"password"`
	FromAddress string `json:"from_address" transform:"lowercase"`
	FromName    string `json:"from_name"`
}

func (f *ServerForm) Rules() validation.Rules {
	if f.Host == "" {
		return validation.For(f)
	}
	return validation.For(f,
		rule.Field(&f.Host, rule.Max(253), rule.Func(hostName)),
		rule.Field(&f.Port, rule.Required, rule.In(smtpplugin.Ports...)),
		rule.Field(&f.Encryption, rule.Required, rule.In(string(smtpplugin.TLS), string(smtpplugin.StartTLS))),
		rule.Field(&f.Username, rule.Max(200)),
		rule.Field(&f.Password, rule.Max(500)),
		rule.Field(&f.FromAddress, rule.Required, rule.Email, rule.Max(150)),
		rule.Field(&f.FromName, rule.Max(100)),
	)
}

func hostName(_ context.Context, field validation.Field) error {
	host := field.String()
	if strings.ContainsAny(host, " /:@?#[]") {
		return field.Fail("Enter the server's host name only, such as smtpplugin.example.com.")
	}
	return nil
}

func saveServer(ctx context.Context, form *ServerForm) error {
	if form.Host == "" {
		return settings.PutMany(ctx, map[string]string{
			KeyHost: "", KeyPort: "", KeyEncryption: "", KeyUsername: "",
			KeyPassword: "", KeyFromAddress: "", KeyFromName: "", KeyLastError: "",
		})
	}
	values := map[string]string{
		KeyHost:        form.Host,
		KeyPort:        strconv.Itoa(form.Port),
		KeyEncryption:  form.Encryption,
		KeyUsername:    form.Username,
		KeyFromAddress: form.FromAddress,
		KeyFromName:    form.FromName,
		KeyLastError:   "",
	}
	if form.Username == "" {
		values[KeyPassword] = ""
	} else if form.Password != "" {
		sealed, err := crypt.EncryptString(ctx, form.Password)
		if err != nil {
			return err
		}
		values[KeyPassword] = sealed
	}
	return settings.PutMany(ctx, values)
}

func UpdateServer(r *web.Request) *web.Response {
	form, err := r.Validate[ServerForm]()
	if err != nil {
		return web.Fail(err)
	}
	before, _, err := loadServer(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := saveServer(r, &form); err != nil {
		return web.Fail(err)
	}
	after, _, err := loadServer(r)
	if err != nil {
		return web.Fail(err)
	}
	oplog.SetChanges(r, serverChanges(before), serverChanges(after))
	inertia.Flash(r, "status", "Mail server saved.")
	return web.RedirectRoute("settings.edit")
}

// StoreServerTest sends a test email to the signed-in user through the
// saved server alone, never the platform's, so its error is the server's.
func StoreServerTest(r *web.Request) *web.Response {
	server, ok, err := loadServer(r)
	if err != nil {
		return web.Fail(err)
	}
	if !ok {
		inertia.Flash(r, "error", "Save a mail server first.")
		return web.RedirectRoute("settings.edit")
	}
	user := authz.User(r)
	site, _ := settings.Get(r, settings.KeySiteName, "")
	email, err := mail.To(user).Render(r, mail.Message{
		Subject: "Test email",
		Text:    "Your workspace can send email through " + server.Host + ".",
	})
	if err != nil {
		return web.Fail(err)
	}
	email.From = server.From(site)

	sendErr := server.Transport(r).Send(r, email)
	if err := recordError(r, sendErr); err != nil {
		return web.Fail(err)
	}
	if sendErr != nil {
		inertia.Flash(r, "error", "The mail server refused the test email: "+sendErr.Error())
		return web.RedirectRoute("settings.edit")
	}
	inertia.Flash(r, "status", "Test email sent to "+user.Email+".")
	return web.RedirectRoute("settings.edit")
}

func serverChanges(s Server) map[string]any {
	return map[string]any{
		KeyHost: s.Host, KeyPort: s.Port, KeyEncryption: s.Encryption, KeyUsername: s.Username,
		KeyFromAddress: s.FromAddress, KeyFromName: s.FromName, "mail_password_set": s.HasPassword,
	}
}

// send is the workspace mailer's hook: the workspace's own server, while its
// plan includes custom mail and it saved one.
func send(ctx context.Context, email *mail.Email) (bool, error) {
	server, ok, err := loadServer(ctx)
	if err != nil {
		return false, err
	}
	if !ok || !features.Enabled(ctx, CustomMail) {
		return false, nil
	}
	own := *email
	own.From = server.From(email.From.Name)
	sendErr := server.Transport(ctx).Send(ctx, &own)
	if err := recordError(ctx, sendErr); err != nil {
		laravel.Report(ctx, err)
	}
	return true, sendErr
}

// serverSection is the server's form on Settings, on plans with custom mail.
var serverSection = module.Section{
	Page: "settings",
	Props: func(r *web.Request) (any, error) {
		if !features.Enabled(r, CustomMail) {
			return nil, nil
		}
		server, _, err := loadServer(r)
		if err != nil {
			return nil, err
		}
		return map[string]any{"server": server}, nil
	},
}
