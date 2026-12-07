// Package telegram connects a Laravel for Go application to Telegram: a
// notification channel that posts to a group, supergroup or channel through
// a bot (see [ChannelName]). Install it by listing it in the application's
// options:
//
//	laravel.Options{
//		Packages: []laravel.Package{telegram.New()},
//	}
//
// Each send names its bot and chat in a [Route], so one install can post for
// many bots. TELEGRAM_API_URL points the package at a Bot API server other
// than api.telegram.org, such as a self-hosted one or a relay for servers
// that can't reach Telegram; HTTPS_PROXY works too.
package telegram

import (
	"cmp"
	"fmt"
	"net/url"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/notification"
)

// Config holds the package's settings, read from the environment by [New]'s
// package and then changed by its configure functions.
type Config struct {
	// APIURL is the Bot API server, https://api.telegram.org unless set.
	APIURL string
}

// Package is the installable package.
type Package struct {
	configure []func(cfg *Config)
}

// New returns the package. Each configure function runs after the
// environment is read, so code can override any setting.
func New(configure ...func(cfg *Config)) *Package {
	return &Package{configure: configure}
}

// Register registers the notification channel. It fails on a
// TELEGRAM_API_URL that isn't an http or https URL, so a typo stops the
// application from starting.
func (p *Package) Register(app *laravel.Registrar) error {
	cfg, err := p.config(app.Env())
	if err != nil {
		return err
	}
	app.NotificationChannels(notification.NewChannel(ChannelName, Notifiable.TelegramChat, sender(cfg.APIURL)))

	return nil
}

func (p *Package) config(env *config.Env) (Config, error) {
	cfg := Config{APIURL: env.String("TELEGRAM_API_URL", "")}
	for _, configure := range p.configure {
		configure(&cfg)
	}

	return cfg.Complete()
}

// Complete fills in the default API server and checks the one given.
func (cfg Config) Complete() (Config, error) {
	cfg.APIURL = strings.TrimRight(cmp.Or(strings.TrimSpace(cfg.APIURL), "https://api.telegram.org"), "/")
	u, err := url.Parse(cfg.APIURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" {
		return Config{}, fmt.Errorf("telegram: TELEGRAM_API_URL is %q: use a URL such as https://api.telegram.org", cfg.APIURL)
	}

	return cfg, nil
}
