package settings

import (
	"context"
	"strconv"

	"go.laravel.com/inertia"
	"go.laravel.com/str"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/clocktz"
	"app/internal/features"
	"app/internal/i18n"
	"app/internal/module"
	"app/internal/softdelete"
	"app/internal/tenancy"
	"app/modules/media"
	"app/oplog"
)

type Form struct {
	SiteName        string `json:"site_name"`
	SiteDescription string `json:"site_description"`
	PrivacyURL      string `json:"privacy_url"`
	SupportEmail    string `json:"support_email" transform:"lowercase"`
	DefaultTimezone string `json:"default_timezone"`
	DefaultLocale   string `json:"default_locale"`
	LogoMediaID     *int64 `json:"logo_media_id"`
	BrandColor      string `json:"brand_color"`
	SearchIndexing  bool   `json:"search_indexing"`
}

func (f *Form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.SiteName, rule.Required, rule.Max(100)),
		rule.Field(&f.SiteDescription, rule.Max(250)),
		rule.Field(&f.PrivacyURL, rule.URLSchemes("https", "http"), rule.Max(500)),
		rule.Field(&f.SupportEmail, rule.Email, rule.Max(150)),
		rule.Field(&f.DefaultTimezone, rule.Required, rule.In(clocktz.Names()...)),
		rule.Field(&f.DefaultLocale, rule.Required, rule.In(i18n.Codes()...)),
		rule.Field(&f.LogoMediaID, softdelete.Exists[media.MediaFile](), rule.Func(publicLogoImage)),
		rule.Field(&f.BrandColor, rule.In(BrandColors...)),
	)
}

func (f *Form) values() map[string]string {
	logo, indexing := "", "0"
	if f.SearchIndexing {
		indexing = "1"
	}
	if f.LogoMediaID != nil {
		logo = strconv.FormatInt(*f.LogoMediaID, 10)
	}
	return map[string]string{
		KeySiteName:        f.SiteName,
		KeySiteDescription: str.Squish(f.SiteDescription),
		KeyPrivacyURL:      f.PrivacyURL,
		KeySupportEmail:    f.SupportEmail,
		KeyDefaultTz:       f.DefaultTimezone,
		KeyDefaultLocale:   f.DefaultLocale,
		KeyLogoMediaID:     logo,
		KeyBrandColor:      f.BrandColor,
		KeySearchIndexing:  indexing,
	}
}

// save is shared by the web and API handlers; it returns the values it replaced.
func save(ctx context.Context, form *Form) (map[string]string, error) {
	before, _ := general(ctx)
	if err := PutMany(ctx, form.values()); err != nil {
		return before, err
	}
	return before, syncLogo(ctx, form.SiteName, form.LogoMediaID)
}

// general returns the settings the main form edits (generalDefaults).
func general(ctx context.Context) (map[string]string, error) {
	values, err := Map(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(generalDefaults))
	for key := range generalDefaults {
		out[key] = values[key]
	}
	return out, nil
}

func anyValues(values map[string]string) map[string]any {
	out := make(map[string]any, len(values))
	for k, v := range values {
		out[k] = v
	}
	return out
}

func Edit(r *web.Request) *web.Response {
	values, err := general(r)
	if err != nil {
		return web.Fail(err)
	}
	scope := tenancy.ScopeOf(r)
	watermark, err := LoadWatermark(r)
	if err != nil {
		return web.Fail(err)
	}
	sections, err := module.Sections(r, scope, "settings")
	if err != nil {
		return web.Fail(err)
	}
	brandingMedia := scope != module.Platform
	return inertia.Render("admin/settings/Edit", inertia.Props{
		"settings":  values,
		"logo_url":  LogoURL(r),
		"watermark": watermark,
		// Without media protection the tenant has nothing to stamp.
		"watermark_enabled": brandingMedia && features.Enabled(r, features.MediaProtect),
		"branding_media":    brandingMedia,
		"sections":          sections,
	})
}

func Update(r *web.Request) *web.Response {
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}
	if tenancy.ScopeOf(r) == module.Platform {
		before, err := general(r)
		if err != nil {
			return web.Fail(err)
		}
		// The platform console has no media library, so no logo, and no visitors' pages.
		values := form.values()
		delete(values, KeyLogoMediaID)
		delete(values, KeySearchIndexing)
		delete(values, KeySiteDescription)
		delete(values, KeyPrivacyURL)
		if err := PutMany(r, values); err != nil {
			return web.Fail(err)
		}
		oplog.SetChanges(r, anyValues(before), anyValues(values))
		i18n.Flash(r, "status", "Settings saved.")
		return web.RedirectRoute("platform.settings.edit")
	}
	before, err := save(r, &form)
	if err != nil {
		return web.Fail(err)
	}
	oplog.SetChanges(r, anyValues(before), anyValues(form.values()))
	i18n.Flash(r, "status", "Settings saved.")
	return web.RedirectRoute("settings.edit")
}

func APIShow(r *web.Request) *web.Response {
	values, err := general(r)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(values)
}

func APIUpdate(r *web.Request) *web.Response {
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := save(r, &form); err != nil {
		return web.Fail(err)
	}
	return web.JSON(form.values())
}
