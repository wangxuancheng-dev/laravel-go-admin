package settings

import (
	"cmp"
	"context"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/head"
	"go.laravel.com/web"

	"app/internal/module"
	"app/internal/tenancy"
)

// WorkspaceName is the site name the workspace set, else the name its tenant
// was opened under, else "".
func WorkspaceName(ctx context.Context) string {
	if site, err := Get(ctx, KeySiteName, ""); err == nil && strings.TrimSpace(site) != "" {
		return strings.TrimSpace(site)
	}
	if tenant := tenancy.From(ctx).Tenant; tenant != nil {
		return tenant.Name
	}
	return ""
}

// SiteName is WorkspaceName, or the app's name without one.
func SiteName(ctx context.Context) string {
	return cmp.Or(WorkspaceName(ctx), config.From(ctx).App.Name)
}

// SearchIndexing reports whether ctx's workspace lets search engines list its
// pages for visitors. The platform has none to list.
func SearchIndexing(ctx context.Context) bool {
	if tenancy.ScopeOf(ctx) != module.Tenant {
		return false
	}
	on, err := Get(ctx, KeySearchIndexing, "0")
	return err == nil && on == "1"
}

// VisitorHead sets what search engines and link previews read of a page for
// visitors: h under the workspace's name, and path on its one canonical host.
// The site's description and logo stand in for what h leaves out.
func VisitorHead(ctx context.Context, path string, h head.Head) {
	h.SiteName = SiteName(ctx)
	if h.Title == "" {
		h.Title = h.SiteName
	} else {
		h.Title += " · " + h.SiteName
	}
	h.Canonical = head.CanonicalURL(tenancy.CanonicalURL(ctx, path))
	if h.Description == "" {
		h.Description, _ = Get(ctx, KeySiteDescription, "")
	}
	h.TwitterCard = "summary_large_image"
	if len(h.Images) == 0 {
		h.TwitterCard = "summary"
		if logo := LogoURL(ctx); logo != "" {
			h.Images = []head.Image{{URL: logo}}
		}
	}
	if h.Type == "" {
		h.Type = "website"
	}
	head.Merge(ctx, h)
}

// siteTitle titles a workspace's pages with its own name, not the app's,
// until a handler merges a better title.
type siteTitle struct{}

func (siteTitle) Handle(r *web.Request, next web.Next) *web.Response {
	if tenancy.ScopeOf(r) == module.Tenant {
		// The default template adds the app's name, not the workspace's.
		head.Merge(r, head.Head{Title: SiteName(r), TitleTemplate: "%s"})
	}
	return next(r)
}
