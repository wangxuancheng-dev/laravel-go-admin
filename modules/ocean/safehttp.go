package ocean

import (
	"net/http"
	"time"

	"app/internal/safeurl"
	oceanplugin "plugins/ocean"
)

func init() {
	RestoreSafeHTTP()
}

// RestoreSafeHTTP resets the Ocean HTTP client to the SSRF-safe default.
func RestoreSafeHTTP() {
	oceanplugin.SetHTTPClient(&http.Client{
		Timeout:   20 * time.Second,
		Transport: safeurl.Transport(),
	})
}
