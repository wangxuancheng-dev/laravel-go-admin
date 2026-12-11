// Package selfcheck runs the platform's system check. It reuses the probes
// /readyz runs and adds what a public readiness probe must not reveal or can't
// see: whether a worker consumes jobs, whether callback URLs are usable, and
// what each storage disk points at.
package selfcheck

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"go.laravel.com/config"
	"go.laravel.com/queue"

	"app/internal/health"
	"app/internal/module"
	"app/internal/tenancy"
	"app/jobs"
)

const (
	StatusOK      = "ok"
	StatusFailed  = "failed"
	StatusSkipped = "skipped"
)

// WorkerWait is how long the worker check waits for a worker to run its probe.
var WorkerWait = 10 * time.Second

const checkTimeout = 30 * time.Second

// Result is one check's outcome. Error and Note are for operators only.
type Result struct {
	Group      string `json:"group"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	Note       string `json:"note,omitempty"`
	Error      string `json:"error,omitempty"`
	DurationMs int64  `json:"duration_ms"`
}

type check struct {
	group string
	name  string
	run   func(ctx context.Context) (note string, err error)
}

// skipped is returned by a check that doesn't apply to this install.
type skipped string

func (s skipped) Error() string { return string(s) }

// Run executes every check concurrently and returns the results in check order.
func Run(ctx context.Context) []Result {
	list := checks()
	results := make([]Result, len(list))

	var wg sync.WaitGroup
	for i, c := range list {
		wg.Go(func() {
			results[i] = runCheck(ctx, c)
		})
	}
	wg.Wait()

	return results
}

func checks() []check {
	base := []check{
		{"Core", "Database", health.CheckDatabase},
		{"Core", "Redis", health.CheckRedis},
		{"Queue", "Queue connection", health.CheckQueue},
		{"Queue", "Queue worker", checkWorker},
		{"Storage", "Shared private disk", checkStorage},
		{"Callbacks", "APP_URL", checkAppURL},
		{"Callbacks", "Payment callbacks", checkPaymentCallbacks},
	}
	for _, c := range module.Checks(module.Platform) {
		base = append(base, check{c.Group, c.Name, c.Run})
	}

	return base
}

func runCheck(ctx context.Context, c check) Result {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()

	start := time.Now()
	note, err := c.run(ctx)
	result := Result{
		Group:      c.group,
		Name:       c.name,
		Status:     StatusOK,
		Note:       note,
		DurationMs: max(time.Since(start).Milliseconds(), 1),
	}

	var skip skipped
	switch {
	case errors.As(err, &skip):
		result.Status = StatusSkipped
		result.Note = string(skip)
	case err != nil:
		slog.WarnContext(ctx, "System check failed.", "check", c.name, "error", err)
		result.Status = StatusFailed
		result.Error = err.Error()
	}

	return result
}

// checkWorker dispatches a WorkerProbe and waits for a worker to run it. A
// reachable queue with no consumer passes health's queue check but fails here.
func checkWorker(ctx context.Context) (string, error) {
	connection := config.From(ctx).Queue.Default
	_, ok, err := queue.From(ctx).Sizes(ctx, connection, "")
	if err != nil {
		return "", err
	}
	if !ok {
		return "", skipped(connection + " driver runs no separate worker")
	}

	token := uuid.NewString()
	queuedAt := time.Now()
	if _, err := queue.Dispatch(ctx, jobs.WorkerProbe{Token: token}); err != nil {
		return "", fmt.Errorf("dispatch probe: %w", err)
	}

	waitCtx, cancel := context.WithTimeout(ctx, WorkerWait)
	defer cancel()
	key := jobs.WorkerProbeKey(token)
	for {
		ran, err := tenancy.SharedCache(ctx).Has(ctx, key)
		if err != nil {
			return "", err
		}
		if ran {
			return fmt.Sprintf("ran the probe %d ms after it was queued", time.Since(queuedAt).Milliseconds()), nil
		}

		select {
		case <-waitCtx.Done():
			return "", fmt.Errorf("no worker ran the probe within %s: start queue:work for the default queue, and make sure workers share CACHE_STORE with the app", WorkerWait)
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// checkStorage runs health's read/write probe on the shared private disk and
// describes where that disk points, without its credentials.
func checkStorage(ctx context.Context) (string, error) {
	_, err := health.CheckStorage(ctx)
	return describeDisk(ctx, tenancy.SharedPrivateDiskName()), err
}

func describeDisk(ctx context.Context, name string) string {
	switch disk := config.From(ctx).Filesystems.Disks[name].(type) {
	case config.S3Disk:
		return fmt.Sprintf("s3 · bucket %s · %s", disk.Bucket, endpointLabel(disk.Endpoint))
	case config.CloudDisk:
		return fmt.Sprintf("cloud · bucket %s · %s", disk.Bucket, endpointLabel(disk.Endpoint))
	case config.LocalDisk:
		return "local · " + disk.Root
	default:
		return name + " disk"
	}
}

// endpointLabel shows an S3-compatible endpoint's host, never its path or keys.
func endpointLabel(endpoint string) string {
	if endpoint == "" {
		return "AWS S3"
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" {
		return "custom endpoint"
	}

	return u.Host
}

// checkAppURL rejects an APP_URL that payment and login callbacks can't rely
// on: a plain-HTTP or loopback address outside local development.
func checkAppURL(ctx context.Context) (string, error) {
	cfg := config.From(ctx)
	if err := appURLError(cfg.App.URL, cfg.App.Env); err != nil {
		return cfg.App.URL, err
	}
	if cfg.App.Env == config.Local || cfg.App.Env == config.Testing {
		return cfg.App.URL + " (" + string(cfg.App.Env) + ": https not required)", nil
	}

	return cfg.App.URL, nil
}

func appURLError(raw string, env config.Environment) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return fmt.Errorf("APP_URL %q isn't an absolute URL", raw)
	}
	if env == config.Local || env == config.Testing {
		return nil
	}
	if u.Scheme != "https" {
		return fmt.Errorf("APP_URL is %s: payment and login callbacks need https", u.Scheme+"://"+u.Host)
	}
	host := u.Hostname()
	if ip := net.ParseIP(host); host == "localhost" || (ip != nil && (ip.IsLoopback() || ip.IsPrivate())) {
		return fmt.Errorf("APP_URL host %s can't be reached from outside, so callbacks will fail", host)
	}

	return nil
}

// checkPaymentCallbacks lists the notify URLs to register with each enabled
// payment channel, built from APP_URL.
func checkPaymentCallbacks(ctx context.Context) (string, error) {
	base := config.From(ctx).App.URL
	var urls []string
	for _, p := range module.PaymentProviders() {
		if !paymentReady(ctx, p) {
			continue
		}
		if p.Notify != nil {
			urls = append(urls, fmt.Sprintf("%s/payments/%s/notify", base, p.Name))
		}
		if p.PayoutNotify != nil {
			urls = append(urls, fmt.Sprintf("%s/payments/%s/payout/notify", base, p.Name))
		}
	}
	if len(urls) == 0 {
		return "", skipped("no payment channel is enabled")
	}

	return strings.Join(urls, "\n"), nil
}

func paymentReady(ctx context.Context, p module.PaymentProvider) bool {
	if p.Configured != nil {
		return p.Configured(ctx)
	}

	return p.Enabled != nil && p.Enabled()
}
