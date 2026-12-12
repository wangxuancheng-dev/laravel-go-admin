package settings

type Setting struct {
	ID    int64  `json:"id"`
	Key   string `json:"key"`
	Value string `json:"value"`
}

const (
	KeySiteName     = "site_name"
	KeySupportEmail = "support_email"
	KeyDefaultTz    = "default_timezone"
	KeyLogoMediaID  = "logo_media_id"
)

// generalDefaults holds the settings the main form edits, and what each reads
// as before it is first saved. Sections with their own forms (a plugin's, the
// watermark) keep their keys out of it.
var generalDefaults = map[string]string{
	KeySiteName:     "",
	KeySupportEmail: "",
	KeyDefaultTz:    "UTC",
	KeyLogoMediaID:  "",
}
