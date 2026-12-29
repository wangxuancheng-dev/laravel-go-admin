package settings

import (
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/internal/module"
	"app/internal/tenancy"
)

// shareProps owns console branding props: tenant site name and logo; platform
// keeps APP_NAME and no logo. Both consoles share their brand colour, which
// app.html also writes onto <html> so the first paint has it. A tenant that
// saved a default timezone shares it for members who haven't picked one in
// the header switcher.
func shareProps(r *web.Request) (inertia.Props, error) {
	props := inertia.Props{
		"name":        config.From(r).App.Name,
		"logo_url":    "",
		"brand_color": "",
	}
	if color, err := Get(r, KeyBrandColor, ""); err == nil {
		props["brand_color"] = color
	}
	if tenancy.ScopeOf(r) != module.Tenant {
		return props, nil
	}
	props["name"] = SiteName(r)
	props["logo_url"] = LogoURL(r)
	if link, err := Get(r, KeyPrivacyURL, ""); err == nil {
		props["privacy_url"] = link
	}
	if tz, err := Get(r, KeyDefaultTz, ""); err == nil && tz != "" {
		props["default_timezone"] = tz
	}
	return props, nil
}
