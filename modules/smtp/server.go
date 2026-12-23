package smtp

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/lang"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/mail"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	smtpplugin "plugins/smtp"

	"app/authz"
	"app/internal/features"
	"app/internal/i18n"
	"app/internal/module"
	"app/internal/tenancy"
	"app/modules/settings"
	"app/oplog"
	"app/services"
)

const (
	KeyServers = "mail_servers" // JSON list; preferred store

	// Legacy single-server keys; read once then migrated into KeyServers.
	KeyHost        = "mail_host"
	KeyPort        = "mail_port"
	KeyEncryption  = "mail_encryption"
	KeyUsername    = "mail_username"
	KeyPassword    = "mail_password" // encrypted with APP_KEY
	KeyFromAddress = "mail_from_address"
	KeyFromName    = "mail_from_name"
	KeyLastError   = "mail_last_error"

	maxServers = 10
	rrCacheKey = "smtp:rr"
)

// Server is one workspace SMTP account. Enabled servers are tried in
// round-robin order with fail-over; duplicates of host+port+username are kept once.
type Server struct {
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Encryption  string `json:"encryption"`
	Username    string `json:"username"`
	HasPassword bool   `json:"has_password"`
	FromAddress string `json:"from_address"`
	FromName    string `json:"from_name"`
	Enabled     bool   `json:"enabled"`
	LastError   string `json:"last_error"`

	password string
}

type storedServer struct {
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Encryption  string `json:"encryption"`
	Username    string `json:"username"`
	Password    string `json:"password,omitempty"`
	FromAddress string `json:"from_address"`
	FromName    string `json:"from_name"`
	Enabled     bool   `json:"enabled"`
	LastError   string `json:"last_error"`
}

// loadServers returns the workspace's SMTP pool (may be empty).
func loadServers(ctx context.Context) ([]Server, error) {
	values, err := settings.Map(ctx)
	if err != nil {
		return nil, err
	}
	if raw := values[KeyServers]; raw != "" {
		return decodeServers(ctx, raw)
	}
	return legacyServers(ctx, values)
}

func decodeServers(ctx context.Context, raw string) ([]Server, error) {
	var stored []storedServer
	if err := json.Unmarshal([]byte(raw), &stored); err != nil {
		return nil, err
	}
	out := make([]Server, 0, len(stored))
	for _, row := range stored {
		server := Server{
			Host:        row.Host,
			Port:        row.Port,
			Encryption:  row.Encryption,
			Username:    row.Username,
			HasPassword: row.Password != "",
			FromAddress: row.FromAddress,
			FromName:    row.FromName,
			Enabled:     row.Enabled,
			LastError:   row.LastError,
		}
		if server.Port == 0 {
			server.Port = 587
		}
		if server.Encryption == "" {
			server.Encryption = string(smtpplugin.StartTLS)
		}
		if server.HasPassword {
			password, err := crypt.DecryptString(ctx, row.Password)
			if err != nil {
				return nil, err
			}
			server.password = password
		}
		out = append(out, server)
	}
	return out, nil
}

func legacyServers(ctx context.Context, values map[string]string) ([]Server, error) {
	if values[KeyHost] == "" {
		return nil, nil
	}
	server := Server{
		Host:        values[KeyHost],
		Port:        587,
		Encryption:  values[KeyEncryption],
		Username:    values[KeyUsername],
		HasPassword: values[KeyPassword] != "",
		FromAddress: values[KeyFromAddress],
		FromName:    values[KeyFromName],
		Enabled:     true,
		LastError:   values[KeyLastError],
	}
	if port, err := strconv.Atoi(values[KeyPort]); err == nil {
		server.Port = port
	}
	if server.Encryption == "" {
		server.Encryption = string(smtpplugin.StartTLS)
	}
	if server.HasPassword {
		password, err := crypt.DecryptString(ctx, values[KeyPassword])
		if err != nil {
			return nil, err
		}
		server.password = password
	}
	return []Server{server}, nil
}

// loadServer is the first enabled server, for tests that still check a single
// account's last error after a failed send.
func loadServer(ctx context.Context) (Server, bool, error) {
	servers, err := loadServers(ctx)
	if err != nil {
		return Server{}, false, err
	}
	for _, s := range servers {
		if s.Host != "" && s.Enabled {
			return s, true, nil
		}
	}
	if len(servers) > 0 && servers[0].Host != "" {
		return servers[0], true, nil
	}
	return Server{}, false, nil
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

func fingerprint(s Server) string {
	return strings.ToLower(strings.TrimSpace(s.Host)) + "|" + strconv.Itoa(s.Port) + "|" + strings.ToLower(strings.TrimSpace(s.Username))
}

func dedupeServers(servers []Server) []Server {
	seen := map[string]bool{}
	out := make([]Server, 0, len(servers))
	for _, s := range servers {
		if s.Host == "" {
			continue
		}
		key := fingerprint(s)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, s)
	}
	return out
}

func enabledServers(servers []Server) []Server {
	out := make([]Server, 0, len(servers))
	for _, s := range servers {
		if s.Enabled && s.Host != "" {
			out = append(out, s)
		}
	}
	return out
}

func pickStart(ctx context.Context, n int) int {
	if n <= 1 {
		return 0
	}
	total, err := tenancy.Cache(ctx).IncrementOrAdd(ctx, rrCacheKey, 1, 30*24*time.Hour)
	if err != nil {
		return 0
	}
	return int((total - 1) % int64(n))
}

// ServerForm is one account on the settings form. An empty Password keeps the
// saved secret for the same host+port+username.
type ServerForm struct {
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Encryption  string `json:"encryption"`
	Username    string `json:"username"`
	Password    string `json:"password"`
	FromAddress string `json:"from_address" transform:"lowercase"`
	FromName    string `json:"from_name"`
	Enabled     bool   `json:"enabled"`
}

func (f *ServerForm) Rules() validation.Rules {
	if f.Host == "" {
		return validation.For(f)
	}
	return validation.For(f,
		rule.Field(&f.Host, rule.Max(253), rule.Func(hostName)),
		rule.Field(&f.Port, rule.Required, rule.Func(portNumber)),
		rule.Field(&f.Encryption, rule.Required, rule.Func(encryptionName)),
		rule.Field(&f.Username, rule.Max(200)),
		rule.Field(&f.Password, rule.Max(500)),
		rule.Field(&f.FromAddress, rule.Required, rule.Email, rule.Max(150)),
		rule.Field(&f.FromName, rule.Max(100)),
	)
}

type ServersForm struct {
	Servers []ServerForm `json:"servers"`
}

func (f *ServersForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Servers, rule.Max(maxServers)))
}

func hostName(_ context.Context, field validation.Field) error {
	host := field.String()
	if strings.ContainsAny(host, " /:@?#[]") {
		return field.Fail("Enter the server's host name only, such as smtp.example.com.")
	}
	return nil
}

// localMailPort is Mailpit's and MailHog's default SMTP port.
const localMailPort = 1025

// plaintextAllowed is true only on a local install that already allows private
// mail servers, so a local catcher such as Mailpit can be saved without TLS.
func plaintextAllowed(ctx context.Context) bool {
	cfg := config.From(ctx)
	return cfg != nil && cfg.App.Env == config.Local && services.From(ctx).PrivateMailServers()
}

func portNumber(ctx context.Context, field validation.Field) error {
	port, ok := field.Number()
	if ok && (slices.Contains(smtpplugin.Ports, int(port)) || (port == localMailPort && plaintextAllowed(ctx))) {
		return nil
	}
	return field.Fail("Choose a port the server listens on: 587, 465, 25 or 2525.")
}

func encryptionName(ctx context.Context, field validation.Field) error {
	switch field.String() {
	case "", string(smtpplugin.TLS), string(smtpplugin.StartTLS):
		return nil
	case string(smtpplugin.None):
		if plaintextAllowed(ctx) {
			return nil
		}
	}
	return field.Fail("Choose STARTTLS or TLS.")
}

func saveServers(ctx context.Context, forms []ServerForm) error {
	existing, err := loadServers(ctx)
	if err != nil {
		return err
	}
	byKey := map[string]Server{}
	for _, s := range existing {
		byKey[fingerprint(s)] = s
	}

	stored := make([]storedServer, 0, len(forms))
	seen := map[string]bool{}
	for _, form := range forms {
		if form.Host == "" {
			continue
		}
		server := Server{
			Host:        form.Host,
			Port:        form.Port,
			Encryption:  form.Encryption,
			Username:    form.Username,
			FromAddress: form.FromAddress,
			FromName:    form.FromName,
			Enabled:     form.Enabled,
		}
		key := fingerprint(server)
		if seen[key] {
			continue
		}
		seen[key] = true

		password := ""
		prev, had := byKey[key]
		if form.Username == "" {
			password = ""
		} else if form.Password != "" {
			sealed, err := crypt.EncryptString(ctx, form.Password)
			if err != nil {
				return err
			}
			password = sealed
		} else if had && prev.HasPassword {
			sealed, err := crypt.EncryptString(ctx, prev.password)
			if err != nil {
				return err
			}
			password = sealed
		}

		stored = append(stored, storedServer{
			Host:        server.Host,
			Port:        server.Port,
			Encryption:  server.Encryption,
			Username:    server.Username,
			Password:    password,
			FromAddress: server.FromAddress,
			FromName:    server.FromName,
			Enabled:     server.Enabled,
			LastError:   "",
		})
		if len(stored) >= maxServers {
			break
		}
	}

	raw, err := json.Marshal(stored)
	if err != nil {
		return err
	}
	return settings.PutMany(ctx, map[string]string{
		KeyServers:     string(raw),
		KeyHost:        "",
		KeyPort:        "",
		KeyEncryption:  "",
		KeyUsername:    "",
		KeyPassword:    "",
		KeyFromAddress: "",
		KeyFromName:    "",
		KeyLastError:   "",
	})
}

func persistServers(ctx context.Context, servers []Server) error {
	stored := make([]storedServer, 0, len(servers))
	for _, s := range servers {
		password := ""
		if s.HasPassword || s.password != "" {
			sealed, err := crypt.EncryptString(ctx, s.password)
			if err != nil {
				return err
			}
			password = sealed
		}
		stored = append(stored, storedServer{
			Host: s.Host, Port: s.Port, Encryption: s.Encryption, Username: s.Username,
			Password: password, FromAddress: s.FromAddress, FromName: s.FromName,
			Enabled: s.Enabled, LastError: s.LastError,
		})
	}
	raw, err := json.Marshal(stored)
	if err != nil {
		return err
	}
	return settings.Put(ctx, KeyServers, string(raw))
}

func recordServerError(ctx context.Context, servers []Server, index int, sendErr error) error {
	if index < 0 || index >= len(servers) {
		return nil
	}
	message := ""
	if sendErr != nil {
		message = sendErr.Error()
		if len(message) > 500 {
			message = message[:500]
		}
	}
	if servers[index].LastError == message {
		return nil
	}
	servers[index].LastError = message
	return persistServers(ctx, servers)
}

func UpdateServer(r *web.Request) *web.Response {
	form, err := r.Validate[ServersForm]()
	if err != nil {
		return web.Fail(err)
	}
	before, err := loadServers(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := saveServers(r, form.Servers); err != nil {
		return web.Fail(err)
	}
	after, err := loadServers(r)
	if err != nil {
		return web.Fail(err)
	}
	oplog.SetChanges(r, map[string]any{"servers": serverListChanges(before)}, map[string]any{"servers": serverListChanges(after)})
	i18n.Flash(r, "status", "Mail servers saved.")
	return redirectSettings(r)
}

type TestForm struct {
	Index int `json:"index"`
}

func (f *TestForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Index, rule.Min(0), rule.Max(maxServers-1)))
}

// StoreServerTest sends a test email through one saved server alone.
func StoreServerTest(r *web.Request) *web.Response {
	form, err := r.Validate[TestForm]()
	if err != nil {
		return web.Fail(err)
	}
	servers, err := loadServers(r)
	if err != nil {
		return web.Fail(err)
	}
	if form.Index < 0 || form.Index >= len(servers) || servers[form.Index].Host == "" {
		i18n.Flash(r, "error", "Save a mail server first.")
		return redirectSettings(r)
	}
	server := servers[form.Index]
	user := authz.User(r)
	site, _ := settings.Get(r, settings.KeySiteName, "")
	email, err := mail.To(user).Render(r, mail.Message{
		Subject: lang.Get(r, "Test email"),
		Text:    lang.Get(r, "Your workspace can send email through :host.", "host", server.Host),
	})
	if err != nil {
		return web.Fail(err)
	}
	email.From = server.From(site)

	sendErr := server.Transport(r).Send(r, email)
	if err := recordServerError(r, servers, form.Index, sendErr); err != nil {
		return web.Fail(err)
	}
	if sendErr != nil {
		i18n.Flash(r, "error", "The mail server refused the test email: :detail", "detail", sendErr.Error())
		return redirectSettings(r)
	}
	i18n.Flash(r, "status", "Test email sent to :email.", "email", user.Email)
	return redirectSettings(r)
}

func redirectSettings(r *web.Request) *web.Response {
	if tenancy.ScopeOf(r) == module.Platform {
		return web.RedirectRoute("platform.settings.edit")
	}
	return web.RedirectRoute("settings.edit")
}

func serverListChanges(servers []Server) []map[string]any {
	out := make([]map[string]any, 0, len(servers))
	for _, s := range servers {
		out = append(out, map[string]any{
			"host": s.Host, "port": s.Port, "encryption": s.Encryption, "username": s.Username,
			"from_address": s.FromAddress, "from_name": s.FromName, "enabled": s.Enabled,
			"mail_password_set": s.HasPassword,
		})
	}
	return out
}

// send is the workspace mailer's hook: enabled servers on a plan with custom
// mail, tried round-robin with fail-over.
func send(ctx context.Context, email *mail.Email) (bool, error) {
	if !features.Enabled(ctx, CustomMail) {
		return false, nil
	}
	return sendPool(ctx, email)
}

// sendPlatform is the platform mailer's hook: SMTP accounts saved on the
// platform database. With tenancy off there is only one settings table, so
// workspace send already owns it and this returns false (env MAIL_MAILER).
// With tenancy on, reads go through tenancy.Platform so a tenant fall-back
// never picks up the workspace's servers.
func sendPlatform(ctx context.Context, email *mail.Email) (bool, error) {
	if !tenancy.Enabled(ctx) {
		return false, nil
	}
	return sendPool(tenancy.Platform(ctx), email)
}

func sendPool(ctx context.Context, email *mail.Email) (bool, error) {
	servers, err := loadServers(ctx)
	if err != nil {
		return false, err
	}
	pool := enabledServers(dedupeServers(servers))
	if len(pool) == 0 {
		return false, nil
	}
	start := pickStart(ctx, len(pool))
	var last error
	for i := 0; i < len(pool); i++ {
		idx := (start + i) % len(pool)
		server := pool[idx]
		own := *email
		own.From = server.From(email.From.Name)
		sendErr := server.Transport(ctx).Send(ctx, &own)
		fullIdx := indexOfServer(servers, server)
		if err := recordServerError(ctx, servers, fullIdx, sendErr); err != nil {
			laravel.Report(ctx, err)
		}
		if sendErr != nil {
			last = sendErr
			continue
		}
		return true, nil
	}
	return true, last
}

func indexOfServer(servers []Server, want Server) int {
	key := fingerprint(want)
	for i, s := range servers {
		if fingerprint(s) == key {
			return i
		}
	}
	return -1
}

// serverSection is the servers form on tenant Settings (custom_mail plans).
var serverSection = module.Section{
	Page:  "settings",
	Label: "SMTP",
	Props: func(r *web.Request) (any, error) {
		if !features.Enabled(r, CustomMail) {
			return nil, nil
		}
		return serversProps(r)
	},
}

// platformServerSection is the same form on platform Settings (no plan gate).
var platformServerSection = module.Section{
	Page:  "settings",
	Label: "SMTP",
	Props: serversProps,
}

func serversProps(r *web.Request) (any, error) {
	servers, err := loadServers(r)
	if err != nil {
		return nil, err
	}
	return map[string]any{"servers": servers, "plaintext_allowed": plaintextAllowed(r)}, nil
}
