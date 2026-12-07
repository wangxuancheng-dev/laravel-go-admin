package settings

import (
	"context"
	"strconv"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/oplog"
)

const (
	KeyWatermarkText     = "watermark_text"
	KeyWatermarkPosition = "watermark_position"
	KeyWatermarkOpacity  = "watermark_opacity"
	KeyWatermarkViewer   = "watermark_viewer"
	KeyWatermarkLogo     = "watermark_logo"

	WatermarkBottomRight = "bottom-right"
	WatermarkTiled       = "tiled"
)

// Watermark is how the tenant's watermark looks. Nothing is stamped by
// default: a record that wants its images watermarked (an article, say) asks
// media for stamped copies when it publishes them. Viewer is the one policy
// here: private images are stamped with whoever views them. Logo overlays the
// workspace logo from Branding on published stamps (not viewer stamps).
type Watermark struct {
	Text     string `json:"text"`
	Position string `json:"position"`
	Opacity  int    `json:"opacity"`
	Viewer   bool   `json:"viewer"`
	Logo     bool   `json:"logo"`
}

// LoadWatermark reads the settings, with defaults for a tenant that never saved them.
func LoadWatermark(ctx context.Context) (Watermark, error) {
	values, err := Map(ctx)
	if err != nil {
		return Watermark{}, err
	}
	wm := Watermark{
		Text:     values[KeyWatermarkText],
		Position: values[KeyWatermarkPosition],
		Opacity:  40,
		Viewer:   values[KeyWatermarkViewer] == "1",
		Logo:     values[KeyWatermarkLogo] == "1",
	}
	if wm.Position != WatermarkTiled {
		wm.Position = WatermarkBottomRight
	}
	if opacity, err := strconv.Atoi(values[KeyWatermarkOpacity]); err == nil {
		wm.Opacity = opacity
	}
	return wm, nil
}

// StampText is the text stamped copies carry: the configured text, else the
// workspace's site name, else the app name.
func (wm Watermark) StampText(ctx context.Context) string {
	if text := strings.TrimSpace(wm.Text); text != "" {
		return text
	}
	if site, err := Get(ctx, KeySiteName, ""); err == nil && strings.TrimSpace(site) != "" {
		return strings.TrimSpace(site)
	}
	return config.From(ctx).App.Name
}

type WatermarkForm struct {
	Text     string `json:"text"`
	Position string `json:"position"`
	Opacity  int    `json:"opacity"`
	Viewer   bool   `json:"viewer"`
	Logo     bool   `json:"logo"`
}

func (f *WatermarkForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Text, rule.Max(60)),
		rule.Field(&f.Position, rule.Required, rule.In(WatermarkBottomRight, WatermarkTiled)),
		rule.Field(&f.Opacity, rule.Required, rule.Min(10), rule.Max(90)),
	)
}

func (f *WatermarkForm) values() map[string]string {
	viewer, logo := "0", "0"
	if f.Viewer {
		viewer = "1"
	}
	if f.Logo {
		logo = "1"
	}
	return map[string]string{
		KeyWatermarkText:     f.Text,
		KeyWatermarkPosition: f.Position,
		KeyWatermarkOpacity:  strconv.Itoa(f.Opacity),
		KeyWatermarkViewer:   viewer,
		KeyWatermarkLogo:     logo,
	}
}

func saveWatermark(ctx context.Context, form *WatermarkForm) (Watermark, Watermark, error) {
	before, err := LoadWatermark(ctx)
	if err != nil {
		return before, before, err
	}
	if err := PutMany(ctx, form.values()); err != nil {
		return before, before, err
	}
	after, err := LoadWatermark(ctx)
	return before, after, err
}

func UpdateWatermark(r *web.Request) *web.Response {
	form, err := r.Validate[WatermarkForm]()
	if err != nil {
		return web.Fail(err)
	}
	before, after, err := saveWatermark(r, &form)
	if err != nil {
		return web.Fail(err)
	}
	oplog.SetChanges(r, watermarkChanges(before), watermarkChanges(after))
	inertia.Flash(r, "status", "Watermark saved.")
	return web.RedirectRoute("settings.edit")
}

func APIShowWatermark(r *web.Request) *web.Response {
	wm, err := LoadWatermark(r)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(wm)
}

func APIUpdateWatermark(r *web.Request) *web.Response {
	form, err := r.Validate[WatermarkForm]()
	if err != nil {
		return web.Fail(err)
	}
	_, after, err := saveWatermark(r, &form)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(after)
}

func watermarkChanges(wm Watermark) map[string]any {
	return map[string]any{
		KeyWatermarkText:     wm.Text,
		KeyWatermarkPosition: wm.Position,
		KeyWatermarkOpacity:  wm.Opacity,
		KeyWatermarkViewer:   wm.Viewer,
		KeyWatermarkLogo:     wm.Logo,
	}
}
