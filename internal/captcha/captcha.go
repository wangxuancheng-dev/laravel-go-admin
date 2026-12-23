// Package captcha verifies ALTCHA (self-hosted proof of work), Turnstile or
// hCaptcha tokens when configured.
package captcha

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/httpclient"

	"app/internal/i18n"
)

const (
	DriverOff       = "off"
	DriverTurnstile = "turnstile"
	DriverHCaptcha  = "hcaptcha"
	DriverALTCHA    = "altcha"
)

type Config struct {
	Driver    string
	SiteKey   string
	SecretKey string
}

// ConfigFromEnv reads CAPTCHA_*. The captcha is on unless CAPTCHA_DRIVER=off:
// an unset driver means ALTCHA, which signs with a key derived from APP_KEY
// when CAPTCHA_SECRET_KEY is empty, so a fresh install is protected without
// any setup.
func ConfigFromEnv(env *config.Env) Config {
	cfg := Config{
		Driver:    strings.ToLower(strings.TrimSpace(env.String("CAPTCHA_DRIVER", ""))),
		SiteKey:   strings.TrimSpace(env.String("CAPTCHA_SITE_KEY", "")),
		SecretKey: strings.TrimSpace(env.String("CAPTCHA_SECRET_KEY", "")),
	}
	if cfg.Driver == "" {
		cfg.Driver = DriverALTCHA
	}
	if cfg.Driver == DriverALTCHA && cfg.SecretKey == "" {
		if appKey := strings.TrimSpace(env.String("APP_KEY", "")); appKey != "" {
			mac := hmac.New(sha256.New, []byte(appKey))
			mac.Write([]byte("captcha:altcha"))
			cfg.SecretKey = hex.EncodeToString(mac.Sum(nil))
		}
	}
	return cfg
}

// Problem explains a configuration that would leave the captcha off without
// anyone choosing that: an unknown driver or a hosted one missing its keys.
func (c Config) Problem() string {
	switch c.Driver {
	case DriverOff:
		return ""
	case DriverALTCHA:
		if c.SecretKey == "" {
			return "CAPTCHA_DRIVER=altcha needs CAPTCHA_SECRET_KEY or APP_KEY"
		}
	case DriverTurnstile, DriverHCaptcha:
		if c.SecretKey == "" || c.SiteKey == "" {
			return "CAPTCHA_DRIVER=" + c.Driver + " needs CAPTCHA_SITE_KEY and CAPTCHA_SECRET_KEY"
		}
	default:
		return "CAPTCHA_DRIVER=" + c.Driver + " is unknown (use altcha, turnstile, hcaptcha or off)"
	}
	return ""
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
	ErrFailed = i18n.NewError("Captcha verification failed.")
	// ErrUnavailable is returned when the provider can't be asked; the cause is logged.
	ErrUnavailable = i18n.NewError("The captcha couldn't be checked right now. Please try again.")
)
