// Package metrics exposes Prometheus metrics: HTTP requests, latency,
// concurrency, DB connection pool, queue backlog/outcomes, payment webhooks,
// and tenant counts. GET /metrics serves them; gauges are refreshed by a tick.
package metrics

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/queue"
	"go.laravel.com/web"

	"app/internal/health"
	"app/internal/tenancy"
)

// RefreshEvery is how often the DB pool, queue and tenant gauges are read.
// Prometheus scrapes more often; the gauges are not worth a query per scrape.
const RefreshEvery = 30 * time.Second

var (
	requests = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "http_requests_total",
		Help: "HTTP requests served by the web and API groups, by matched route pattern.",
	}, []string{"method", "route", "status"})

	requestDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "http_request_duration_seconds",
		Help:    "HTTP request latency in seconds, by method and matched route pattern.",
		Buckets: prometheus.DefBuckets,
	}, []string{"method", "route"})

	requestsInFlight = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "http_requests_in_flight",
		Help: "Number of HTTP requests currently being served.",
	})

	dbConnections = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "db_connections",
		Help: "Database connection pool counts by state (open, in_use, idle, max_open).",
	}, []string{"state"})

	queueJobs = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "queue_jobs",
		Help: "Jobs on a queue by state (pending, delayed, reserved), for drivers that can count them.",
	}, []string{"connection", "queue", "state"})

	queueJobsProcessed = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "queue_jobs_processed_total",
		Help: "Queued job attempts finished by a worker, by queue and outcome.",
	}, []string{"queue", "outcome"})

	queueJobsFailed = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "queue_jobs_failed_total",
		Help: "Queued jobs that failed permanently on a worker, by queue.",
	}, []string{"queue"})

	queueFailedJobs = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "queue_failed_jobs",
		Help: "Current number of rows in the failed_jobs table (visible even when queue:work runs in a separate process).",
	})

	paymentWebhooks = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "payment_webhooks_total",
		Help: "Incoming payment provider callbacks by provider, kind, and outcome.",
	}, []string{"provider", "kind", "outcome"})

	tenants = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "tenants",
		Help: "Tenants by status; only reported when tenancy is on.",
	}, []string{"status"})
)

// Requests records request count, latency and in-flight concurrency by method,
// route pattern and status. The pattern, not the path, labels it, so ids in
// URLs don't multiply series.
type Requests struct{}

func (Requests) Handle(r *web.Request, next web.Next) *web.Response {
	requestsInFlight.Inc()
	defer requestsInFlight.Dec()

	start := time.Now()
	res := next(r)
	if res == nil {
		return nil
	}
	route := r.Route().URI
	if route == "" {
		route = "unmatched"
	}
	status := res.Status
	if status == 0 {
		status = 200
	}
	requests.WithLabelValues(r.Method, route, strconv.Itoa(status)).Inc()
	requestDuration.WithLabelValues(r.Method, route).Observe(time.Since(start).Seconds())
	return res
}

// Listeners returns queue event listeners that record processed and failed jobs.
func Listeners() []laravel.Listener {
	return []laravel.Listener{
		laravel.Listen(onJobProcessed),
		laravel.Listen(onJobFailed),
	}
}

func onJobProcessed(_ context.Context, e queue.JobProcessed) error {
	name := e.Job.Queue
	if name == "" {
		name = "default"
	}
	queueJobsProcessed.WithLabelValues(name, e.Outcome.String()).Inc()
	return nil
}

func onJobFailed(_ context.Context, e queue.JobFailed) error {
	name := e.Job.Queue
	if name == "" {
		name = "default"
	}
	queueJobsFailed.WithLabelValues(name).Inc()
	return nil
}

// RecordPaymentWebhook increments the payment webhook counter.
func RecordPaymentWebhook(provider, kind string, ok bool) {
	outcome := "failed"
	if ok {
		outcome = "ok"
	}
	paymentWebhooks.WithLabelValues(provider, kind, outcome).Inc()
}

// Tick refreshes the DB pool, queue and tenant gauges; run it in the server process.
var Tick = laravel.Tick{
	Name:        "metrics-refresh",
	Every:       RefreshEvery,
	Immediately: true,
	When:        func(host laravel.Host) bool { return host.IsServer() },
	Run:         Refresh,
}

// Refresh reads the DB pool stats, queue backlog and tenant counts.
func Refresh(ctx context.Context) error {
	refreshDB(ctx)
	refreshQueues(ctx)
	refreshFailedJobs(ctx)
	refreshRedis(ctx)
	if tenancy.Enabled(ctx) {
		return refreshTenants(tenancy.Platform(ctx))
	}
	return nil
}

func refreshFailedJobs(ctx context.Context) {
	n, err := db.SelectOne[int64](tenancy.Platform(ctx), "select count(*) from failed_jobs")
	if err != nil {
		return
	}
	queueFailedJobs.Set(float64(n))
}

func refreshDB(ctx context.Context) {
	conn := db.From(tenancy.Platform(ctx))
	if conn == nil {
		return
	}
	pool := conn.Pool()
	if pool == nil {
		return
	}
	stats := pool.Stats()
	dbConnections.WithLabelValues("open").Set(float64(stats.OpenConnections))
	dbConnections.WithLabelValues("in_use").Set(float64(stats.InUse))
	dbConnections.WithLabelValues("idle").Set(float64(stats.Idle))
	dbConnections.WithLabelValues("max_open").Set(float64(stats.MaxOpenConnections))
}

func refreshQueues(ctx context.Context) {
	connection := config.From(ctx).Queue.Default
	for _, name := range health.QueueNames {
		sizes, ok, err := queue.From(ctx).Sizes(ctx, connection, name)
		if err != nil {
			slog.WarnContext(ctx, "Queue backlog metrics failed.", "queue", name, "error", err)
			continue
		}
		if !ok {
			continue
		}
		if name == "" {
			name = "default"
		}
		queueJobs.WithLabelValues(connection, name, "pending").Set(float64(sizes.Pending))
		queueJobs.WithLabelValues(connection, name, "delayed").Set(float64(sizes.Delayed))
		queueJobs.WithLabelValues(connection, name, "reserved").Set(float64(sizes.Reserved))
	}
}

func refreshTenants(ctx context.Context) error {
	rows, err := db.Select[struct {
		Status string
		Total  int64
	}](ctx, "select status, count(*) as total from tenants group by status")
	if err != nil {
		return err
	}
	// Reset first so a status that no longer has tenants reads zero.
	tenants.Reset()
	for _, row := range rows {
		tenants.WithLabelValues(row.Status).Set(float64(row.Total))
	}
	return nil
}
