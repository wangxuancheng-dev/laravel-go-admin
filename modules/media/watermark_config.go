package media

import "context"

// WatermarkConfig is how stamped copies look. Settings fills it; media never
// imports settings, so modules that store files can import media freely.
type WatermarkConfig struct {
	Text    string
	Tiled   bool
	Opacity int
	Viewer  bool
	// Logo stamps the workspace logo when LogoMediaID names a public image.
	Logo        bool
	LogoMediaID int64
}

type watermarkLoader func(ctx context.Context) (WatermarkConfig, error)

var loadWatermark watermarkLoader = func(context.Context) (WatermarkConfig, error) {
	return WatermarkConfig{Opacity: 40}, nil
}

// SetWatermarkLoader is called from settings' init so media can stamp without
// importing the settings package.
func SetWatermarkLoader(fn watermarkLoader) {
	if fn == nil {
		panic("media: watermark loader is required")
	}
	loadWatermark = fn
}
