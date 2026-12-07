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
