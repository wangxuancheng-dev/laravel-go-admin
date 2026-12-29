package settings

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/internal/tenancy"
	"app/modules/media"
)

// appIconSizes are the icon sizes browsers ask of an installable site; each
// has a default in public/app-icon-<size>.png.
var appIconSizes = []int{192, 512}

// storeIconSize is the icon app stores ask for; the workspace's own app is
// built with it.
const storeIconSize = 1024

func publicRoutes(route *routing.Router) {
	route.Get("/manifest.webmanifest", WebManifest).Name("public.manifest")
	for _, size := range append(appIconSizes, storeIconSize) {
		route.Get(fmt.Sprintf("/app-icon/%d.png", size), appIcon(size)).Name(fmt.Sprintf("public.app-icon.%d", size))
	}
}

type manifestIcon struct {
	Src   string `json:"src"`
	Sizes string `json:"sizes"`
	Type  string `json:"type"`
}

// WebManifest lets visitors install the workspace's site on their home screen,
// under its own name and logo.
func WebManifest(r *web.Request) *web.Response {
	icons := make([]manifestIcon, len(appIconSizes))
	for i, size := range appIconSizes {
		icons[i] = manifestIcon{
			// The logo's id makes a new logo a new address.
			Src:   fmt.Sprintf("/app-icon/%d.png?v=%d", size, logoMediaID(r)),
			Sizes: fmt.Sprintf("%dx%d", size, size),
			Type:  "image/png",
		}
	}
	name := SiteName(r)
	return web.JSON(map[string]any{
		"id":               "/",
		"name":             name,
		"short_name":       name,
		"start_url":        "/",
		"scope":            "/",
		"display":          "standalone",
		"background_color": "#ffffff",
		"icons":            icons,
	}).WithHeader("Content-Type", "application/manifest+json")
}

// appIcon serves the workspace's logo as an app icon, or the default one while
// it has no logo that can be drawn.
func appIcon(size int) web.Handler {
	return func(r *web.Request) *web.Response {
		var icon []byte
		if id := logoMediaID(r); id > 0 {
			var err error
			icon, err = tenancy.Cache(r).Remember(r, fmt.Sprintf("app-icon:%d:%d", id, size), time.Hour, func(ctx context.Context) ([]byte, error) {
				return media.AppIcon(ctx, id, size)
			})
			if err != nil {
				return web.Fail(err)
			}
		}
		if icon == nil {
			if size == storeIconSize {
				return web.Abort(http.StatusNotFound)
			}
			return web.Redirect(fmt.Sprintf("/app-icon-%d.png", size)).WithStatus(http.StatusFound)
		}
		return web.Text(string(icon)).
			WithHeader("Content-Type", "image/png").
			WithHeader("Cache-Control", "public, max-age=3600")
	}
}
