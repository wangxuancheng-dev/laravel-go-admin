package settings

import (
	"context"

	"app/internal/i18n"
)

type Setting struct {
	ID    int64  `json:"id"`
	Key   string `json:"key"`
	Value string `json:"value"`
}

const (
	KeySiteName     = "site_name"
	KeySupportEmail = "support_email"
	KeyDefaultTz    = "default_timezone"
	// KeyDefaultLocale is the language of what the workspace's team reads
	// together (group chat alerts) and of mail to someone who hasn't used the
	// console yet.
	KeyDefaultLocale = "default_locale"
	KeyLogoMediaID   = "logo_media_id"
)

// generalDefaults holds the settings the main form edits, and what each reads
// as before it is first saved. Sections with their own forms (a plugin's, the
// watermark) keep their keys out of it.
var generalDefaults = map[string]string{
	KeySiteName:      "",
	KeySupportEmail:  "",
	KeyDefaultTz:     "UTC",
	KeyDefaultLocale: string(i18n.DefaultLocale),
	KeyLogoMediaID:   "",
}

// DefaultLocale is ctx's workspace language (KeyDefaultLocale), or
// i18n.DefaultLocale when it was never set.
func DefaultLocale(ctx context.Context) i18n.Locale {
	values, err := Map(ctx)
	if err != nil || values[KeyDefaultLocale] == "" {
		return i18n.DefaultLocale
	}
	return i18n.Parse(values[KeyDefaultLocale])
}
