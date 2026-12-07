package sentry_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	sentrysdk "github.com/getsentry/sentry-go"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"

	"plugins/sentry"
)

const dsn = "https://public@o0.ingest.sentry.io/1"

type recorder struct {
	mu     sync.Mutex
	events []*sentrysdk.Event
}

func (r *recorder) Configure(sentrysdk.ClientOptions)     {}
func (r *recorder) Flush(time.Duration) bool              { return true }
func (r *recorder) FlushWithContext(context.Context) bool { return true }
func (r *recorder) Close()                                {}
func (r *recorder) SendEvent(event *sentrysdk.Event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, event)
}

func (r *recorder) errors() []*sentrysdk.Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []*sentrysdk.Event
	for _, event := range r.events {
		if len(event.Exception) > 0 {
			out = append(out, event)
		}
	}
	return out
}

func app(t *testing.T, configure ...func(*sentry.Config)) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, laravel.Options{Packages: []laravel.Package{sentry.New(configure...)}})
}

func TestReportedErrorsOpenAnIssue(t *testing.T) {
	sent := &recorder{}
	client := app(t, func(cfg *sentry.Config) {
		cfg.DSN = dsn
		cfg.Environment = "staging"
		cfg.Transport = sent
	})

	laravel.Report(client.Context(), errors.New("charge declined"))

	events := sent.errors()
	if len(events) != 1 || events[0].Exception[0].Value != "charge declined" || events[0].Environment != "staging" {
		t.Fatalf("events = %+v", events)
	}
}

func TestNoDSNSendsNothing(t *testing.T) {
	sent := &recorder{}
	client := app(t, func(cfg *sentry.Config) { cfg.Transport = sent })

	laravel.Report(client.Context(), errors.New("charge declined"))

	if len(sent.errors()) != 0 {
		t.Fatalf("events = %+v", sent.events)
	}
}
