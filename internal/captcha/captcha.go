// Package captcha verifies ALTCHA (self-hosted proof of work), Turnstile or
// hCaptcha tokens when configured.
package captcha

import (
	"context"
	"errors"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"time"

	"go.laravel.com/httpclient"
)

const (
	DriverOff       = ""
	DriverTurnstile = "turnstile"
	DriverHCaptcha  = "hcaptcha"
	DriverALTCHA    = "altcha"
)

// Config is read from the process environment.
type Config struct {
	Driver    string
	SiteKey   string
	SecretKey string
}

func FromEnv() Config {
	return Config{
		Driver:    strings.ToLower(strings.TrimSpace(os.Getenv("CAPTCHA_DRIVER"))),
		SiteKey:   strings.TrimSpace(os.Getenv("CAPTCHA_SITE_KEY")),
		SecretKey: strings.TrimSpace(os.Getenv("CAPTCHA_SECRET_KEY")),
	}
}

// Enabled reports whether verification should run. ALTCHA runs on this
// server, so it needs only the secret it signs challenges with.
func (c Config) Enabled() bool {
	switch c.Driver {
	case DriverALTCHA:
		return c.SecretKey != ""
	case DriverTurnstile, DriverHCaptcha:
		return c.SecretKey != "" && c.SiteKey != ""
	}
	return false
}

// PageProps are what a form page needs to show the configured widget; an
// ALTCHA page gets a fresh challenge with each render.
func PageProps(ctx context.Context, cfg Config) map[string]any {
	props := map[string]any{
		"captcha_enabled":  cfg.Enabled(),
		"captcha_driver":   cfg.Driver,
		"captcha_site_key": cfg.SiteKey,
	}
	if cfg.Enabled() && cfg.Driver == DriverALTCHA {
		props["captcha_challenge"] = NewChallenge(ctx, cfg.SecretKey)
	}
	return props
}

// Verify checks response token. Empty config always succeeds (local/dev).
func Verify(ctx context.Context, cfg Config, token, remoteIP string) error {
	if !cfg.Enabled() {
		return nil
	}
	if strings.TrimSpace(token) == "" {
		return ErrFailed
	}
	if cfg.Driver == DriverALTCHA {
		return verifyALTCHA(ctx, cfg.SecretKey, token)
	}
	endpoint := "https://challenges.cloudflare.com/turnstile/v0/siteverify"
	if cfg.Driver == DriverHCaptcha {
		endpoint = "https://hcaptcha.com/siteverify"
	}
	form := url.Values{"secret": {cfg.SecretKey}, "response": {token}}
	if remoteIP != "" {
		form.Set("remoteip", remoteIP)
	}
	// Only a request that never got an answer is retried: the provider burns a
	// token once it has seen it, so a second look at a rejection would fail anyway.
	res, err := httpclient.Form(form).
		Timeout(5*time.Second).
		Retry(2, 300*time.Millisecond).
		RetryWhen(func(err error, _ int) bool {
			_, unreachable := errors.AsType[*httpclient.ConnectionError](err)
			return unreachable
		}).
		TotalTimeout(10*time.Second).
		Post(ctx, endpoint)
	if err != nil {
		slog.WarnContext(ctx, "Captcha provider couldn't be reached.", "driver", cfg.Driver, "error", err)
		return ErrUnavailable
	}
	out, err := res.JSON[struct {
		Success bool `json:"success"`
	}]()
	if err != nil {
		slog.WarnContext(ctx, "Captcha provider sent an unreadable answer.", "driver", cfg.Driver, "status", res.Status, "error", err)
		return ErrUnavailable
	}
	if !out.Success {
		return ErrFailed
	}
	return nil
}

var (
	// ErrFailed is returned when the provider rejects the token.
	ErrFailed = errors.New("Captcha verification failed.")
	// ErrUnavailable is returned when the provider can't be asked; the cause is logged.
	ErrUnavailable = errors.New("The captcha couldn't be checked right now. Please try again.")
)
