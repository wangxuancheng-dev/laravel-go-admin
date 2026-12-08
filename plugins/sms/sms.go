// Package sms sends text messages through Aliyun SMS or Tencent Cloud SMS, the
// two gateways mainland China carriers accept (a message there is a signature
// plus an approved template with variables, not free text), or through Twilio,
// which takes free text.
// Install it by listing it in the application's options:
//
//	laravel.Options{
//		Packages: []laravel.Package{sms.New()},
//	}
//
// SMS_DRIVER (aliyun, tencent or twilio) picks the gateway, and its credentials come
// from env; with no driver the package is off. The package adds:
//
//   - [Package.Send] and [From], for a message to one number,
//   - [Codes], one-time verification codes kept in the cache under keys the
//     caller scopes,
//   - a notification channel ([ChannelName]) for alerts to a [Route].
//
// It is named apart from the framework's own "sms" channel, which sends free
// text through Telnyx.
package sms

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/notification"
)

const (
	Aliyun  = "aliyun"
	Tencent = "tencent"
	Twilio  = "twilio"
)

// Config holds the package's settings, read from the environment by
// [Package.Register] and then changed by its configure functions.
type Config struct {
	// Driver is the gateway: [Aliyun], [Tencent] or [Twilio]. SMS_DRIVER sets
	// it; empty turns the package off.
	Driver string
	// SignName is the approved signature that opens every message. SMS_SIGN_NAME.
	// Twilio needs none; when set it leads the text as "[SignName] ".
	SignName string
	// CodeTemplate is the approved template for verification codes, with one
	// variable, code. SMS_TEMPLATE_CODE. For Twilio it is the text itself, with
	// {code} where the code goes ("Your verification code is {code}" unless set).
	CodeTemplate string
	// AlertTemplate is the template for alerts, with two variables in this
	// order: title, then body (Tencent's {1} and {2}). SMS_TEMPLATE_ALERT. For
	// Twilio it is the text itself, with {title} and {body} ("{title}: {body}"
	// unless set).
	AlertTemplate string
	// DefaultCountry is the calling code for a number written without one,
	// such as 13800138000. SMS_DEFAULT_COUNTRY, 86 unless set.
	DefaultCountry string
	// Login and PasswordReset tell the app module which sign-in paths to
	// offer: SMS_LOGIN (off unless set) and SMS_PASSWORD_RESET (on unless
	// set). The package itself ignores them.
	Login         bool
	PasswordReset bool

	AliyunAccessKeyID     string // ALIYUN_SMS_ACCESS_KEY_ID
	AliyunAccessKeySecret string // ALIYUN_SMS_ACCESS_KEY_SECRET
	AliyunEndpoint        string // ALIYUN_SMS_ENDPOINT, https://dysmsapi.aliyuncs.com unless set

	TencentSecretID  string // TENCENT_SMS_SECRET_ID
	TencentSecretKey string // TENCENT_SMS_SECRET_KEY
	TencentAppID     string // TENCENT_SMS_SDK_APP_ID, the SMS application's SdkAppId
	TencentRegion    string // TENCENT_SMS_REGION, ap-guangzhou unless set
	TencentEndpoint  string // TENCENT_SMS_ENDPOINT, https://sms.tencentcloudapi.com unless set

	TwilioAccountSID string // TWILIO_ACCOUNT_SID
	TwilioAuthToken  string // TWILIO_AUTH_TOKEN
	TwilioFrom       string // TWILIO_FROM, the sending number in E.164 form (or an alphanumeric sender ID)
	TwilioEndpoint   string // TWILIO_SMS_ENDPOINT, https://api.twilio.com unless set
}

// Enabled reports whether a driver is set with every credential it needs, so
// messages can be sent.
func (c Config) Enabled() bool {
	switch c.Driver {
	case Aliyun:
		return c.AliyunAccessKeyID != "" && c.AliyunAccessKeySecret != "" && c.SignName != ""
	case Tencent:
		return c.TencentSecretID != "" && c.TencentSecretKey != "" && c.TencentAppID != "" && c.SignName != ""
	case Twilio:
		return c.TwilioAccountSID != "" && c.TwilioAuthToken != "" && c.TwilioFrom != ""
	}
	return false
}

// Package is the installable package, and its own service: [From] returns
// the one an application installed.
type Package struct {
	configure []func(cfg *Config)
	cfg       Config
	// resolve, when set by the app module, prefers platform Settings over the
	// env snapshot taken at Register.
	resolve func(ctx context.Context) (Config, error)
}

// New returns the package. Each configure function runs after the
// environment is read, so code can override any setting.
func New(configure ...func(cfg *Config)) *Package {
	return &Package{configure: configure}
}

// SetResolver lets the app load Config from platform Settings at send time.
// When the resolver returns an enabled config, it wins over env; otherwise
// the package keeps the env snapshot from Register.
func (p *Package) SetResolver(resolve func(ctx context.Context) (Config, error)) {
	p.resolve = resolve
}

// Register registers the notification channel and the service. It fails on a
// driver or endpoint that can never work, so a typo stops the application
// from starting; a missing credential only leaves the package off.
func (p *Package) Register(app *laravel.Registrar) error {
	cfg, err := p.config(app.Env())
	if err != nil {
		return err
	}
	p.cfg = cfg
	app.Services(p)
	app.NotificationChannels(notification.NewChannel(ChannelName, Notifiable.SMSRoute, p.deliver))

	return nil
}

// From returns the Package that ctx's application installed.
func From(ctx context.Context) *Package {
	return laravel.ServicesOf[*Package](ctx)
}

// Config returns the env snapshot taken at Register.
func (p *Package) Config() Config { return p.cfg }

// ConfigFor returns the settings in effect for ctx: platform Settings when
// the app set a resolver and that config is enabled, else the env snapshot.
func (p *Package) ConfigFor(ctx context.Context) Config {
	if p.resolve != nil {
		if cfg, err := p.resolve(ctx); err == nil && cfg.Driver != "" {
			if completed, err := cfg.Complete(); err == nil {
				return completed
			}
		}
	}
	return p.cfg
}

// Enabled reports whether the env snapshot can send.
func (p *Package) Enabled() bool { return p.cfg.Enabled() }

// EnabledFor reports whether messages can be sent for ctx.
func (p *Package) EnabledFor(ctx context.Context) bool {
	return p.ConfigFor(ctx).Enabled()
}

// ConfigFromEnv reads the settings the package would start with, for code
// that decides at boot whether SMS is on, such as the operators' alert
// numbers.
func ConfigFromEnv(env *config.Env) (Config, error) {
	return new(Package).config(env)
}

func (p *Package) config(env *config.Env) (Config, error) {
	cfg := Config{
		Driver:         strings.ToLower(strings.TrimSpace(env.String("SMS_DRIVER", ""))),
		SignName:       env.String("SMS_SIGN_NAME", ""),
		CodeTemplate:   env.String("SMS_TEMPLATE_CODE", ""),
		AlertTemplate:  env.String("SMS_TEMPLATE_ALERT", ""),
		DefaultCountry: env.String("SMS_DEFAULT_COUNTRY", ""),
		Login:          env.Bool("SMS_LOGIN", false),
		PasswordReset:  env.Bool("SMS_PASSWORD_RESET", true),

		AliyunAccessKeyID:     env.String("ALIYUN_SMS_ACCESS_KEY_ID", ""),
		AliyunAccessKeySecret: env.String("ALIYUN_SMS_ACCESS_KEY_SECRET", ""),
		AliyunEndpoint:        env.String("ALIYUN_SMS_ENDPOINT", ""),

		TencentSecretID:  env.String("TENCENT_SMS_SECRET_ID", ""),
		TencentSecretKey: env.String("TENCENT_SMS_SECRET_KEY", ""),
		TencentAppID:     env.String("TENCENT_SMS_SDK_APP_ID", ""),
		TencentRegion:    env.String("TENCENT_SMS_REGION", ""),
		TencentEndpoint:  env.String("TENCENT_SMS_ENDPOINT", ""),

		TwilioAccountSID: env.String("TWILIO_ACCOUNT_SID", ""),
		TwilioAuthToken:  env.String("TWILIO_AUTH_TOKEN", ""),
		TwilioFrom:       env.String("TWILIO_FROM", ""),
		TwilioEndpoint:   env.String("TWILIO_SMS_ENDPOINT", ""),
	}
	for _, configure := range p.configure {
		configure(&cfg)
	}

	return cfg.Complete()
}

// Complete fills in defaults and checks the driver and endpoints.
func (c Config) Complete() (Config, error) {
	c.DefaultCountry = strings.TrimPrefix(cmp.Or(strings.TrimSpace(c.DefaultCountry), "86"), "+")
	c.AliyunEndpoint = strings.TrimRight(cmp.Or(strings.TrimSpace(c.AliyunEndpoint), "https://dysmsapi.aliyuncs.com"), "/")
	c.TencentEndpoint = strings.TrimRight(cmp.Or(strings.TrimSpace(c.TencentEndpoint), "https://sms.tencentcloudapi.com"), "/")
	c.TencentRegion = cmp.Or(strings.TrimSpace(c.TencentRegion), "ap-guangzhou")
	c.TwilioEndpoint = strings.TrimRight(cmp.Or(strings.TrimSpace(c.TwilioEndpoint), "https://api.twilio.com"), "/")
	c.TwilioFrom = strings.TrimSpace(c.TwilioFrom)

	switch c.Driver {
	case "", Aliyun, Tencent:
	case Twilio:
		c.CodeTemplate = cmp.Or(c.CodeTemplate, defaultTwilioCode)
		c.AlertTemplate = cmp.Or(c.AlertTemplate, defaultTwilioAlert)
	default:
		return Config{}, fmt.Errorf("sms: SMS_DRIVER is %q: use %s, %s or %s", c.Driver, Aliyun, Tencent, Twilio)
	}
	for name, endpoint := range map[string]string{"ALIYUN_SMS_ENDPOINT": c.AliyunEndpoint, "TENCENT_SMS_ENDPOINT": c.TencentEndpoint, "TWILIO_SMS_ENDPOINT": c.TwilioEndpoint} {
		if u, err := url.Parse(endpoint); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.Path != "" || u.RawQuery != "" {
			return Config{}, fmt.Errorf("sms: %s is %q: use a URL such as https://dysmsapi.aliyuncs.com", name, endpoint)
		}
	}

	return c, nil
}
