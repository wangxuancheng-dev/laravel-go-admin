package tenancy

import (
	"context"
	"net"
	"net/url"
	"strings"

	"go.laravel.com/config"
)

// TenantURL builds an absolute URL on the tenant subdomain.
// Scheme and port follow APP_URL (the public origin): include :8000 when
// APP_URL has it, omit the port when nginx (or similar) terminates on 80/443.
func TenantURL(ctx context.Context, tenantCode, path string) string {
	host := tenantCode + "." + ConfigFrom(ctx).BaseDomain
	return AbsoluteURL(ctx, host, path)
}

// ConsoleURL is the absolute URL of path in ctx's console, for a link that
// leaves the app, such as one in an email.
func ConsoleURL(ctx context.Context, path string) string {
	return HostURL(ctx, Path(ctx, path))
}

// HostURL is the absolute URL of path on the host that serves ctx's console
// (the tenant's host, the platform host, or APP_URL without tenancy), for
// what is outside the console, such as the home page or a public file.
func HostURL(ctx context.Context, path string) string {
	if tenant := From(ctx).Tenant; tenant != nil {
		return TenantURL(ctx, tenant.Code, path)
	}
	if host := ConfigFrom(ctx).PlatformHost; Enabled(ctx) && host != "" {
		return AbsoluteURL(ctx, host, path)
	}
	return strings.TrimRight(config.From(ctx).App.URL, "/") + path
}

// AbsoluteURL joins host and path using APP_URL's public scheme and port.
func AbsoluteURL(ctx context.Context, host, path string) string {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" {
		return path
	}
	if path == "" {
		path = "/"
	} else if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}

	scheme, port := "http", ""
	if u, err := url.Parse(config.From(ctx).App.URL); err == nil {
		if u.Scheme != "" {
			scheme = u.Scheme
		}
		port = u.Port()
	}
	if port != "" && !defaultPort(scheme, port) && !strings.Contains(host, ":") {
		host = net.JoinHostPort(host, port)
	}
	return (&url.URL{Scheme: scheme, Host: host, Path: path}).String()
}

func defaultPort(scheme, port string) bool {
	return (scheme == "http" && port == "80") || (scheme == "https" && port == "443")
}
