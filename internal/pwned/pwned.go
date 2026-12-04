// Package pwned checks passwords against Have I Been Pwned (k-anonymity).
package pwned

import (
	"bufio"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
)

const (
	ModeOff  = "off"
	ModeHIBP = "hibp"
	apiPath  = "/range/"
)

type settings struct {
	mode      string
	apiBase   string
	userAgent string
}

var (
	current = atomic.Pointer[settings]{}
	client  = &http.Client{
		Timeout: 5 * time.Second,
		// Env-configured base URL must not follow redirects (SSRF / open redirect).
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
)

func init() {
	current.Store(defaults())
}

func defaults() *settings {
	return &settings{
		mode:      ModeOff,
		apiBase:   "https://api.pwnedpasswords.com",
		userAgent: "laravel-go-admin",
	}
}

func load() *settings {
	if s := current.Load(); s != nil {
		return s
	}
	return defaults()
}

// ApplyEnv reads PASSWORD_BREACH_CHECK (hibp|off) and optional PASSWORD_BREACH_URL
// (test/mock base). Call from bootstrap.Configure so .env and test Env both apply.
func ApplyEnv(env *config.Env) {
	if env == nil {
		return
	}
	next := defaults()
	m := strings.ToLower(strings.TrimSpace(env.String("PASSWORD_BREACH_CHECK", ModeOff)))
	if m == ModeHIBP {
		next.mode = ModeHIBP
	}
	if base := strings.TrimRight(strings.TrimSpace(env.String("PASSWORD_BREACH_URL", "")), "/"); base != "" {
		next.apiBase = base
	}
	if name := strings.TrimSpace(env.String("APP_NAME", "")); name != "" {
		next.userAgent = name
	}
	current.Store(next)
}

// Enabled reports whether HIBP checks run.
func Enabled() bool {
	return load().mode == ModeHIBP
}

// NotBreached rejects passwords found in HIBP when enabled. Empty values and
// API failures are skipped (fail-open) so outages do not block account ops.
var NotBreached = rule.Func(func(ctx context.Context, field validation.Field) error {
	value := field.String()
	if value == "" || !Enabled() {
		return nil
	}
	breached, err := Compromised(ctx, value)
	if err != nil {
		slog.WarnContext(ctx, "password breach check failed open", "error", err)
		return nil
	}
	if breached {
		return field.Fail("This password has appeared in a data breach. Please choose another.")
	}
	return nil
})

// Compromised reports whether password appears in the Pwned Passwords range API.
func Compromised(ctx context.Context, password string) (bool, error) {
	sum := sha1.Sum([]byte(password))
	hash := strings.ToUpper(hex.EncodeToString(sum[:]))
	prefix, suffix := hash[:5], hash[5:]
	cfg := load()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cfg.apiBase+apiPath+prefix, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("User-Agent", cfg.userAgent)
	req.Header.Set("Add-Padding", "true")

	res, err := client.Do(req)
	if err != nil {
		return false, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<20))
		return false, fmt.Errorf("pwned: unexpected status %d", res.StatusCode)
	}
	return matchSuffix(io.LimitReader(res.Body, 1<<20), suffix)
}

func matchSuffix(r io.Reader, suffix string) (bool, error) {
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		hexPart, _, _ := strings.Cut(line, ":")
		if strings.EqualFold(strings.TrimSpace(hexPart), suffix) {
			return true, nil
		}
	}
	return false, scanner.Err()
}
