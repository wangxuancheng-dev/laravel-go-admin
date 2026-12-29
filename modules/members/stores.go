package members

import (
	"context"
	"encoding/json"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/features"
	"app/internal/i18n"
	"app/internal/module"
	"app/modules/settings"
	"app/oplog"
)

// KeyAppStores holds, as JSON, where the workspace's own app can be downloaded.
const KeyAppStores = "member_app_stores"

// AppStores is where members get the workspace's own app, and the newest build
// each store offers: a phone with an older one is asked to update. The stores
// are the shell's build targets, which it names in its user agent.
type AppStores struct {
	IOSURL      string `json:"ios_url"`
	IOSBuild    int64  `json:"ios_build"`
	GoogleURL   string `json:"google_url"`
	GoogleBuild int64  `json:"google_build"`
	ChinaURL    string `json:"china_url"`
	ChinaBuild  int64  `json:"china_build"`
}

func (f *AppStores) Rules() validation.Rules {
	https := []validation.Rule{rule.URLSchemes("https"), rule.Max(500)}
	// The largest build number Google Play takes.
	build := rule.Between(0, 2_100_000_000)
	return validation.For(f,
		rule.Field(&f.IOSURL, https...), rule.Field(&f.IOSBuild, build),
		rule.Field(&f.GoogleURL, https...), rule.Field(&f.GoogleBuild, build),
		rule.Field(&f.ChinaURL, https...), rule.Field(&f.ChinaBuild, build),
	)
}

func loadAppStores(ctx context.Context) (AppStores, error) {
	var s AppStores
	raw, err := settings.Get(ctx, KeyAppStores, "{}")
	if err != nil {
		return s, err
	}
	return s, json.Unmarshal([]byte(raw), &s)
}

// listed is what visitors' pages are told: only the stores that have the app.
func (f AppStores) listed() map[string]any {
	out := map[string]any{}
	for store, app := range map[string]struct {
		url   string
		build int64
	}{"ios": {f.IOSURL, f.IOSBuild}, "google": {f.GoogleURL, f.GoogleBuild}, "china": {f.ChinaURL, f.ChinaBuild}} {
		if app.url != "" {
			out[store] = map[string]any{"url": app.url, "build": app.build}
		}
	}
	return out
}

var appStoresSection = module.Section{
	Page:  "settings",
	Label: "Member app",
	Props: func(r *web.Request) (any, error) {
		if !features.Enabled(r, Feature) {
			return nil, nil
		}
		stores, err := loadAppStores(r)
		if err != nil {
			return nil, err
		}
		return map[string]any{"stores": stores}, nil
	},
}

func UpdateAppStores(r *web.Request) *web.Response {
	form, err := r.Validate[AppStores]()
	if err != nil {
		return web.Fail(err)
	}
	before, err := loadAppStores(r)
	if err != nil {
		return web.Fail(err)
	}
	raw, err := json.Marshal(form)
	if err != nil {
		return web.Fail(err)
	}
	if err := settings.Put(r, KeyAppStores, string(raw)); err != nil {
		return web.Fail(err)
	}
	oplog.SetChanges(r, map[string]any{KeyAppStores: before}, map[string]any{KeyAppStores: form})
	i18n.Flash(r, "status", "Settings saved.")
	return web.RedirectRoute("settings.edit")
}
