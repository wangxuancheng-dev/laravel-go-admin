// Package captcha verifies Turnstile / hCaptcha tokens when configured.
package captcha

import (
	"context"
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
	res, err := httpclient.Form(form).Timeout(8*time.Second).Post(ctx, endpoint)
	if err != nil {
		return err
	}
	out, err := res.JSON[struct {
		Success bool `json:"success"`
	}]()
	if err != nil {
		return err
	}
	if !out.Success {
		return ErrFailed
	}
	return nil
}

// ErrFailed is returned when the provider rejects the token.
var ErrFailed = errFailed{}

type errFailed struct{}

func (errFailed) Error() string { return "Captcha verification failed." }
