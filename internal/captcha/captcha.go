// Package captcha verifies Turnstile / hCaptcha tokens when configured.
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

// Enabled reports whether verification should run.
func (c Config) Enabled() bool {
	return (c.Driver == DriverTurnstile || c.Driver == DriverHCaptcha) && c.SecretKey != "" && c.SiteKey != ""
}

// Verify checks response token. Empty config always succeeds (local/dev).
func Verify(ctx context.Context, cfg Config, token, remoteIP string) error {
	if !cfg.Enabled() {
		return nil
	}
	if strings.TrimSpace(token) == "" {
		return ErrFailed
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
