package models

import "time"

const (
	SecLoginSuccess         = "login.success"
	SecLoginFailed          = "login.failed"
	SecNewDevice            = "login.new_device"
	SecLogout               = "logout"
	SecTwoFactorChallenge   = "two_factor.challenge"
	SecTwoFactorSuccess     = "two_factor.success"
	SecTwoFactorFailed      = "two_factor.failed"
	SecTwoFactorCleared     = "two_factor.cleared"
	SecSessionsRevoked      = "sessions.revoked"
	SecSessionRevoked       = "session.revoked"
	SecUserDisabled         = "user.disabled"
	SecUserEnabled          = "user.enabled"
	SecImpersonation        = "impersonation"
	SecPasskeyRegister      = "passkey.register"
	SecPasskeyLogin         = "passkey.login"
	SecPasskeyFailed        = "passkey.failed"
	SecBackupDownloaded     = "backup.downloaded"
	SecSigningKeyDownloaded = "signing_key.downloaded"
	SecPlatformOpsRun       = "platform.ops.run"
	SecAPIClientIPDenied    = "api_client.ip_denied"
	SecDataRevealed         = "personal_data.revealed"
)

// SecEvents lists every Sec* event, in the order the security log filter
// offers them (tests/lint checks none is missing).
var SecEvents = []string{
	SecLoginSuccess, SecLoginFailed, SecNewDevice, SecLogout,
	SecTwoFactorChallenge, SecTwoFactorSuccess, SecTwoFactorFailed, SecTwoFactorCleared,
	SecPasskeyRegister, SecPasskeyLogin, SecPasskeyFailed,
	SecSessionsRevoked, SecSessionRevoked, SecUserDisabled, SecUserEnabled,
	SecImpersonation, SecBackupDownloaded, SecSigningKeyDownloaded, SecPlatformOpsRun,
	SecAPIClientIPDenied, SecDataRevealed,
}

type SecurityLog struct {
	ID        int64     `json:"id"`
	UserID    *int64    `json:"user_id"`
	Email     *string   `json:"email"`
	Event     string    `json:"event"`
	IP        *string   `json:"ip"`
	UserAgent *string   `json:"user_agent"`
	Meta      *string   `json:"meta"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	User      *User     `json:"user,omitzero" model:"belongs_to"`
}
