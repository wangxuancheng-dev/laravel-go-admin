package settings

import (
	"context"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"

	"app/internal/softdelete"
	"app/internal/tenancy"
	"app/modules/media"
)

const (
	usableType  = "workspace"
	workspaceID = 1
)

func init() {
	media.RegisterUsable(media.Usable{
		Type:        usableType,
		Label:       "Workspace",
		SourceLabel: "Workspace settings",
		Href:        func(int64) string { return "/settings" },
	})
	media.SetWatermarkLoader(func(ctx context.Context) (media.WatermarkConfig, error) {
		wm, err := LoadWatermark(ctx)
		if err != nil {
			return media.WatermarkConfig{}, err
		}
		cfg := media.WatermarkConfig{
			Text:    wm.StampText(ctx),
			Tiled:   wm.Position == WatermarkTiled,
			Opacity: wm.Opacity,
			Viewer:  wm.Viewer,
			Logo:    wm.Logo,
		}
		if wm.Logo {
			cfg.LogoMediaID = logoMediaID(ctx)
		}
		return cfg, nil
	})
}

func logoMediaID(ctx context.Context) int64 {
	raw, err := Get(ctx, KeyLogoMediaID, "")
	if err != nil {
		return 0
	}
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id < 1 {
		return 0
	}
	return id
}

// LogoURL is the public URL of the workspace logo, or "" when unset / not public.
func LogoURL(ctx context.Context) string {
	raw, err := Get(ctx, KeyLogoMediaID, "")
	if err != nil {
		return ""
	}
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id < 1 {
		return ""
	}
	file, err := model.Query[media.MediaFile]().Scope(softdelete.Alive[media.MediaFile]).Find(ctx, id)
	if err != nil || file.Private() || !strings.HasPrefix(file.Mime, "image/") {
		return ""
	}
	variant, err := model.Query[media.MediaVariant]().
		Where("media_file_id", "=", file.ID).
		Where("kind", "=", media.VariantThumb).
		First(ctx)
	if err == nil {
		return tenancy.PublicURL(ctx, variant.Path)
	}
	return tenancy.PublicURL(ctx, file.Path)
}

func syncLogo(ctx context.Context, siteName string, logoID *int64) error {
	var ids []int64
	if logoID != nil {
		ids = []int64{*logoID}
	}
	return media.SyncIDs(ctx, usableType, workspaceID, siteName, ids...)
}

func publicLogoImage(ctx context.Context, field validation.Field) error {
	if field.Empty() {
		return nil
	}
	n, ok := field.Number()
	if !ok || n < 1 || n != float64(int64(n)) {
		return field.Fail("The selected logo is invalid.")
	}
	file, err := model.Query[media.MediaFile]().Scope(softdelete.Alive[media.MediaFile]).Find(ctx, int64(n))
	if err != nil {
		if db.IsNotFound(err) {
			return field.Fail("The selected logo is invalid.")
		}
		return err
	}
	if !strings.HasPrefix(file.Mime, "image/") {
		return field.Fail("The logo must be an image.")
	}
	if file.Private() {
		return field.Fail("The logo must be a public file.")
	}
	return nil
}
