package settings

import (
	"context"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/head"

	"app/internal/module"
	"app/internal/tenancy"
)

// SiteName is the workspace's name, or the app's while it has none.
func SiteName(ctx context.Context) string {
	if site, err := Get(ctx, KeySiteName, ""); err == nil && strings.TrimSpace(site) != "" {
		return strings.TrimSpace(site)
	}
	return config.From(ctx).App.Name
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
	// The default template adds the app's name, not the workspace's.
	h.TitleTemplate = "%s"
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
