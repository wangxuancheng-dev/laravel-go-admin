package routes

import (
	"go.laravel.com/config"
	"go.laravel.com/routing"

	"app/handlers/health"
)

// Bare holds the routes outside any console, with no session or CSRF check.
// /up stays the framework's liveness route; /healthz is its alias for tooling
// that expects the Kubernetes names.
func Bare(route *routing.Router, cfg *config.Config) {
	route.Get("/healthz", health.Live).Name("health.live")
	route.Get("/readyz", health.Ready).Name("health.ready")
	route.Handle("GET /metrics", health.Metrics()).Name("metrics")
	route.Get("/client-ip", health.ClientIP).Name("client-ip")
	route.Get("/internal/tls/ask", health.TLSAsk).Name("tls.ask")
}
