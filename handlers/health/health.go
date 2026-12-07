// Package health serves the probes orchestrators call: liveness, readiness
// and Prometheus metrics. None of them sign in; they sit outside the consoles.
package health

import (
	"crypto/subtle"
	"net/http"
	"strings"

	"github.com/prometheus/client_golang/prometheus/promhttp"

	"go.laravel.com/web"

	"app/internal/health"
	"app/services"
)

// Live answers while the process serves requests, like /up.
func Live(r *web.Request) *web.Response {
	return web.JSON(map[string]string{"status": "ok"}).WithHeader("Cache-Control", "no-store")
}

// Ready answers 503 while the database, queue or storage is unreachable, so a
// load balancer stops sending traffic without restarting the process.
func Ready(r *web.Request) *web.Response {
	report, ok := health.Ready(r)
	res := web.JSON(report).WithHeader("Cache-Control", "no-store")
	if !ok {
		res = res.WithStatus(http.StatusServiceUnavailable)
	}
	return res
}

// Metrics serves Prometheus metrics. With METRICS_TOKEN set, a scraper must
// send it as a bearer token.
func Metrics() http.Handler {
	metrics := promhttp.Handler()
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if token := services.From(req.Context()).MetricsToken(); token != "" && !bearer(req, token) {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		metrics.ServeHTTP(w, req)
	})
}

func bearer(req *http.Request, token string) bool {
	got, ok := strings.CutPrefix(req.Header.Get("Authorization"), "Bearer ")
	return ok && subtle.ConstantTimeCompare([]byte(got), []byte(token)) == 1
}
