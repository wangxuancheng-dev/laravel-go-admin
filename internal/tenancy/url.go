package tenancy

import (
	"cmp"
	"context"
	"net"
	"net/url"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/urls"
	"go.laravel.com/web"

	"app/models"
)

// InConsole reports whether r asks for a console page, rather than one for
// visitors or the sign-in both consoles share.
func InConsole(r *web.Request) bool {
	return strings.HasPrefix(r.URL.Path+"/", Path(r, "/"))
}

// TenantURL is the absolute URL of path where the tenant's staff sign in: a
// domain set aside for its console, or its subdomain.
func TenantURL(ctx context.Context, tenant models.Tenant, path string) string {
	return AbsoluteURL(ctx, TenantConsoleHost(ctx, tenant), path)
}

// TenantConsoleHost is the host TenantURL links to.
func TenantConsoleHost(ctx context.Context, tenant models.Tenant) string {
	return cmp.Or(tenantHost(ctx, tenant, models.DomainConsole), subdomain(ctx, tenant))
}

func subdomain(ctx context.Context, tenant models.Tenant) string {
	return tenant.Code + "." + ConfigFrom(ctx).BaseDomain
}

// ConsoleURL is the absolute URL of path in ctx's console, for a link that
// leaves the app, such as one in an email.
func ConsoleURL(ctx context.Context, path string) string {
	return purposeURL(ctx, models.DomainConsole, Path(ctx, path))
}

// HostURL is the absolute URL of path outside the console, such as the home
// page or a public file, on the host visitors use: one set aside for them, or
// else the tenant's subdomain, the platform host, or APP_URL without tenancy.
func HostURL(ctx context.Context, path string) string {
	return purposeURL(ctx, models.DomainPublic, path)
}

// VisitorURL is HostURL for a link made in a request: it stays on the
// request's own host if that is set aside for visitors, or none is.
func VisitorURL(ctx context.Context, path string) string {
	if From(ctx).Purpose == models.DomainPublic ||
		Serves(ctx, models.DomainPublic) && setAside(ctx, models.DomainPublic) == "" {
		return urls.To(ctx, path)
	}
	return HostURL(ctx, path)
}

// CanonicalURL is the one address search engines should list a visitors' page
// under, whichever host it is open on: a domain set aside for visitors, else
// one of the tenant's that serves everything, else HostURL.
func CanonicalURL(ctx context.Context, path string) string {
	path, query, _ := strings.Cut(path, "?")
	url := HostURL(ctx, path)
	if tenant := From(ctx).Tenant; tenant != nil && setAside(ctx, models.DomainPublic) == "" {
		if host := tenantHost(ctx, *tenant, ""); host != "" {
			url = AbsoluteURL(ctx, host, path)
		}
	}
	if query != "" {
		url += "?" + query
	}
	return url
}

func purposeURL(ctx context.Context, purpose, path string) string {
	if host := setAside(ctx, purpose); host != "" {
		return AbsoluteURL(ctx, host, path)
	}
	if tenant := From(ctx).Tenant; tenant != nil {
		return AbsoluteURL(ctx, subdomain(ctx, *tenant), path)
	}
	if host := ConfigFrom(ctx).PlatformHost; Enabled(ctx) && host != "" {
		return AbsoluteURL(ctx, host, path)
	}
	return strings.TrimRight(config.From(ctx).App.URL, "/") + path
}

// AbsoluteURL joins host and path using APP_URL's public scheme and port:
// include :8000 when APP_URL has it, omit the port when nginx (or similar)
// terminates on 80/443.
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
