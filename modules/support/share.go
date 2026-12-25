package support

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/internal/features"
	"app/modules/settings"
)

// shareProps tells public pages whether /support leads anywhere, for the
// site header's support link.
func shareProps(r *web.Request) (inertia.Props, error) {
	open := false
	if features.Enabled(r, Feature) {
		mode, err := settings.Get(r, keyMode, ModeOff)
		if err != nil {
			return nil, err
		}
		open = mode == ModeOwn || mode == ModeLinks
	}
	return inertia.Props{"support_page": open}, nil
}
