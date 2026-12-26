// Package loginflow finishes a successful credential check (password already
// handled in sessions; social / passkey call AfterCredential).
package loginflow

import (
	"go.laravel.com/auth"
	"go.laravel.com/urls"
	"go.laravel.com/web"

	"app/actions"
	"app/authz"
	"app/handlers/twofactor"
	"app/internal/i18n"
	"app/internal/loginsec"
	"app/internal/tenancy"
	"app/models"
	"app/seclog"
)

// AfterCredential starts a TOTP challenge when enabled, otherwise logs the user in.
func AfterCredential(r *web.Request, user *models.User, remember bool, via string) *web.Response {
	if user.IsDisabled() {
		meta := map[string]any{"reason": "disabled"}
		if via != "" {
			meta["via"] = via
		}
		seclog.FromRequest(r, models.SecLoginFailed, &user.ID, user.Email, meta)
		return i18n.Invalid(r, "email", "This account has been disabled.")
	}
	if user.HasTwoFactor() {
		twofactor.StartChallenge(r, user.ID, remember)
		seclog.FromRequest(r, models.SecTwoFactorChallenge, &user.ID, user.Email, map[string]any{"via": via})
		if r.ExpectsJSON() {
			// Auth routes live at the host root — never under a console prefix.
			return web.JSON(map[string]string{"redirect": "/two-factor/challenge"})
		}
		return web.RedirectRoute("two-factor.challenge")
	}
	if err := auth.Login(r, user, remember); err != nil {
		return web.Fail(err)
	}
	tenancy.BindSession(r)
	actions.StampSession(r)
	meta := map[string]any{}
	if via != "" {
		meta["via"] = via
	}
	seclog.FromRequest(r, models.SecLoginSuccess, &user.ID, user.Email, meta)
	if r.ExpectsJSON() {
		home := tenancy.Path(r, "/dashboard")
		if link, err := urls.Route(r, authz.HomeRoute(r)); err == nil && link != "" {
			home = link
		} else if authz.HomeRoute(r) == "platform.dashboard" {
			home = tenancy.Path(r, "/")
		}
		if intended, ok := r.Session().Pull[string](loginsec.IntendedKey); ok && intended != "" {
			home = intended
		}
		return web.JSON(map[string]string{"redirect": home})
	}
	return auth.RedirectIntendedRoute(authz.HomeRoute(r))
}
