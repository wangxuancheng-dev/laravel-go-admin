// Package health serves the probes orchestrators call: liveness, readiness
// and Prometheus metrics. None of them sign in; they sit outside the consoles.
package health

import (
	"crypto/subtle"
	"net"
	"net/http"
	"strings"

	"github.com/prometheus/client_golang/prometheus/promhttp"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/internal/health"
	"app/internal/tenancy"
	"app/models"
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

// Metrics serves Prometheus metrics. A scraper must send METRICS_TOKEN as a
// bearer token when the token is set (required in production by prodguard).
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

// ClientIP returns the address r.IP() sees (after TRUSTED_PROXIES). Disabled
// when CLIENT_IP_TOKEN is empty; otherwise requires ?token= or Bearer.
func ClientIP(r *web.Request) *web.Response {
	token := services.From(r).ClientIPToken()
	if token == "" {
		return web.Abort(http.StatusNotFound)
	}
	if !clientIPAuthorized(r, token) {
		return web.Abort(http.StatusUnauthorized).WithHeader("WWW-Authenticate", "Bearer")
	}
	return web.JSON(map[string]string{"ip": r.IP()}).WithHeader("Cache-Control", "no-store")
}

func clientIPAuthorized(r *web.Request, token string) bool {
	if got := r.URL.Query().Get("token"); tokenMatch(got, token) {
		return true
	}
	return tokenMatch(r.BearerToken(), token)
}

func bearer(req *http.Request, token string) bool {
	got, ok := strings.CutPrefix(req.Header.Get("Authorization"), "Bearer ")
	return ok && tokenMatch(got, token)
}

func tokenMatch(got, want string) bool {
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

// TLSAsk answers reverse-proxy On-Demand TLS checks (such as Caddy's
// on_demand_tls.ask): returns 200 only for the platform host, a ready tenant's
// base subdomain, or a verified custom domain belonging to a ready tenant.
// Only loopback or private *peers* may call it — keyed off the TCP RemoteAddr,
// not r.IP(), so X-Forwarded-For cannot spoof past TRUSTED_PROXIES.
func TLSAsk(r *web.Request) *web.Response {
	if !internalClient(peerIP(r)) {
		return web.Abort(http.StatusForbidden)
	}
	host := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("domain")))
	if host == "" {
		return web.Abort(http.StatusBadRequest)
	}
	cfg := tenancy.ConfigFrom(r)
	if cfg.PlatformHost != "" && host == strings.ToLower(cfg.PlatformHost) {
		return web.Text("ok").WithHeader("Cache-Control", "no-store")
	}
	if !tenancy.Enabled(r) {
		return web.Abort(http.StatusNotFound)
	}
	platform := tenancy.Platform(r)

	domain, err := model.Query[models.TenantDomain]().
		Where("host", "=", host).
		Where("status", "=", models.DomainVerified).
		First(platform)
	if err == nil {
		tenant, tErr := model.Query[models.Tenant]().Find(platform, domain.TenantID)
		if tErr == nil && tenant.IsServing() {
			return web.Text("ok").WithHeader("Cache-Control", "no-store")
		}
		return web.Abort(http.StatusNotFound)
	}
	if !db.IsNotFound(err) {
		return web.Fail(err)
	}

	if base := strings.ToLower(cfg.BaseDomain); base != "" {
		if code, ok := strings.CutSuffix(host, "."+base); ok && code != "" && !strings.Contains(code, ".") {
			tenant, tErr := model.Query[models.Tenant]().Where("code", "=", code).First(platform)
			if tErr == nil && tenant.IsServing() {
				return web.Text("ok").WithHeader("Cache-Control", "no-store")
			}
		}
	}

	return web.Abort(http.StatusNotFound)
}

func peerIP(r *web.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func internalClient(ipStr string) bool {
	ip := net.ParseIP(strings.TrimSpace(ipStr))
	if ip == nil {
		return false
	}
	return ip.IsLoopback() || ip.IsPrivate()
}
