// Package sentry sends a Laravel for Go application's errors to Sentry: each
// server error opens an issue with a stack, and error log lines arrive as
// Sentry logs, both tagged with the request ID and the values added to the
// request's context. Install it by listing it in the application's options:
//
//	laravel.Options{
//		Packages: []laravel.Package{sentry.New()},
//	}
//
// With SENTRY_DSN empty, as in development and tests, the package registers
// nothing and Sentry sends nothing. A DSN that isn't valid stops the
// application from starting. Traces go through the framework's own OTLP
// exporter (OTEL_* variables), not this package.
package sentry

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	sentrysdk "github.com/getsentry/sentry-go"
	sentryslog "github.com/getsentry/sentry-go/slog"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/log"
	"go.laravel.com/web"
)

// Config holds the package's settings, read from the environment by [New]'s
// package and then changed by its configure functions.
type Config struct {
	// DSN is the project's client key; empty turns the package off.
	DSN string
	// Environment tags events, APP_ENV unless SENTRY_ENVIRONMENT is set.
	Environment string
	// Release tags events with the deployed version (SENTRY_RELEASE).
	Release string
	// Transport sends events; the default posts each one before the report
	// hook returns, so a deploy that stops the server can't drop it.
	Transport sentrysdk.Transport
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

// Register starts Sentry and hooks it to the application's log and error
// reports. It does nothing without a DSN.
func (p *Package) Register(app *laravel.Registrar) error {
	cfg := p.config(app.Env())
	if cfg.DSN == "" {
		return nil
	}

	transport := cfg.Transport
	if transport == nil {
		sync := sentrysdk.NewHTTPSyncTransport()
		sync.Timeout = 3 * time.Second
		transport = sync
	}
	// Sentry's log handler sends through the client that exists when the
	// handler is made, so initialize before the application builds its logger.
	if err := sentrysdk.Init(sentrysdk.ClientOptions{
		Dsn:         cfg.DSN,
		Environment: cfg.Environment,
		Release:     cfg.Release,
		Transport:   transport,
	}); err != nil {
		return fmt.Errorf("sentry: %w", err)
	}

	app.LogHandler(func(next slog.Handler) slog.Handler {
		errors := sentryslog.Option{LogLevel: []slog.Level{slog.LevelError}}.NewSentryHandler(context.Background())
		return slog.NewMultiHandler(next, web.LogHandler(errors))
	})
	app.Errors(web.Errors{Report: report})

	return nil
}

func (p *Package) config(env *config.Env) Config {
	cfg := Config{
		DSN:         strings.TrimSpace(env.String("SENTRY_DSN", "")),
		Environment: cmp.Or(strings.TrimSpace(env.String("SENTRY_ENVIRONMENT", "")), env.String("APP_ENV", "production")),
		Release:     strings.TrimSpace(env.String("SENTRY_RELEASE", "")),
	}
	for _, configure := range p.configure {
		configure(&cfg)
	}

	return cfg
}

// report opens a Sentry issue for a server error, tagged with the request's
// ID and the values added to its context.
func report(ctx context.Context, err error) {
	sentrysdk.WithScope(func(scope *sentrysdk.Scope) {
		if id := web.RequestID(ctx); id != "" {
			scope.SetTag("request_id", id)
		}
		for _, attr := range log.Attrs(ctx) {
			scope.SetTag(attr.Key, attr.Value.String())
		}

		sentrysdk.CaptureException(err)
	})
}
