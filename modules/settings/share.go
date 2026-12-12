package settings

import (
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/internal/module"
	"app/internal/tenancy"
)

// shareProps owns console branding props: tenant site name and logo; platform
// keeps APP_NAME and no logo.
func shareProps(r *web.Request) (inertia.Props, error) {
	fallback := config.From(r).App.Name
	props := inertia.Props{
		"name":     fallback,
		"logo_url": "",
	}
	if tenancy.ScopeOf(r) != module.Tenant {
		return props, nil
	}
	site, err := Get(r, KeySiteName, "")
	if err != nil {
		return props, nil
	}
	if site = strings.TrimSpace(site); site != "" {
		props["name"] = site
	}
	props["logo_url"] = LogoURL(r)
	return props, nil
}
