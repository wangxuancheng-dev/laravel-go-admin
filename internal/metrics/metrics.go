// Package metrics exposes Prometheus metrics: request counts, queue backlog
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

// RefreshEvery is how often the queue and tenant gauges are read. Prometheus
// scrapes more often; the gauges are not worth a query per scrape.
const RefreshEvery = 30 * time.Second

var (
	requests = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "http_requests_total",
		Help: "HTTP requests served by the web and API groups, by matched route pattern.",
	}, []string{"method", "route", "status"})

	queueJobs = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "queue_jobs",
		Help: "Jobs on a queue by state (pending, delayed, reserved), for drivers that can count them.",
	}, []string{"connection", "queue", "state"})

	tenants = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "tenants",
		Help: "Tenants by status; only reported when tenancy is on.",
	}, []string{"status"})
)

// Requests counts each request by method, route pattern and status. The
// pattern, not the path, labels it, so ids in URLs don't multiply series.
type Requests struct{}

func (Requests) Handle(r *web.Request, next web.Next) *web.Response {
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
	return res
}

// Tick refreshes the queue and tenant gauges; run it in the server process.
var Tick = laravel.Tick{
	Name:        "metrics-refresh",
	Every:       RefreshEvery,
	Immediately: true,
	When:        func(host laravel.Host) bool { return host.IsServer() },
	Run:         Refresh,
}

// Refresh reads the queue backlog and the tenant counts.
func Refresh(ctx context.Context) error {
	refreshQueues(ctx)
	if tenancy.Enabled(ctx) {
		return refreshTenants(tenancy.Platform(ctx))
	}
	return nil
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
