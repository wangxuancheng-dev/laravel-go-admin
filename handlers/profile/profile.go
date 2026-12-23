package profile

import (
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/authz"
	"app/internal/i18n"
	"app/internal/loginsec"
	"app/internal/module"
	"app/internal/pwned"
	"app/internal/tenancy"
	"app/mails"
	"app/models"
	"app/services"
)

func Me(r *web.Request) *web.Response {
	user := authz.User(r)
	if user == nil && !authz.IsService(r) {
		return web.Fail(auth.ErrUnauthenticated)
	}
	if authz.IsService(r) {
		return web.JSON(map[string]any{
			"service": true,
			"name":    authz.ServiceName(r),
			"scopes":  authz.Scopes(r),
		})
	}

	perms := user.PermissionSlugs()
	if scopes := authz.Scopes(r); len(scopes) > 0 && !(len(scopes) == 1 && scopes[0] == "*") {
		filtered := make([]string, 0, len(perms))
		for _, p := range perms {
			if authz.Can(r, p) {
				filtered = append(filtered, p)
			}
		}
		perms = filtered
	}
	return web.JSON(map[string]any{
		"id":          user.ID,
		"name":        user.Name,
		"email":       user.Email,
		"avatar":      user.Avatar,
		"avatar_url":  AvatarURL(r, user.Avatar),
		"is_admin":    user.IsAdmin() && len(authz.Scopes(r)) == 0,
		"permissions": perms,
		"scopes":      authz.Scopes(r),
	})
}

func Edit(r *web.Request) *web.Response {
	user := authz.User(r)
	passkeys := []models.WebAuthnCredential{}
	if user != nil {
		if rows, err := model.Query[models.WebAuthnCredential]().Where("user_id", "=", user.ID).OrderByDesc("id").Get(r); err == nil {
			passkeys = rows
		}
	}
	sections, err := module.Sections(r, tenancy.ScopeOf(r), "profile")
	if err != nil {
		return web.Fail(err)
	}
	devices, err := actions.ListDevices(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("admin/profile/Edit", inertia.Props{
		"sections":            sections,
		"user":                user,
		"avatar_url":          AvatarURL(r, user.Avatar),
		"two_factor_enabled":  user != nil && user.HasTwoFactor(),
		"two_factor_required": services.From(r).RequireTwoFactor(),
		"passkeys":            passkeys,
		"sessions":            devices,
	})
}

type UpdateForm struct {
	Name                 string      `json:"name"`
	Email                string      `json:"email" transform:"lowercase"`
	Password             string      `json:"password"`
	PasswordConfirmation string      `json:"password_confirmation"`
	CurrentPassword      string      `json:"current_password"`
	Avatar               *web.Upload `json:"avatar"`
	userID               int64
}

func (f *UpdateForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(100)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(150), actions.EmailUnique(f.userID)),
		rule.Field(&f.Password, rule.Password, loginsec.MinLength, pwned.NotBreached, hash.Password, rule.Confirmed),
		rule.Field(&f.CurrentPassword, rule.Max(255)),
		rule.Field(&f.Avatar, rule.Image, rule.Max(2048)),
	)
}

func Update(r *web.Request) *web.Response {
	user := authz.User(r)
	if user == nil {
		return web.Fail(auth.ErrUnauthenticated)
	}
	form := UpdateForm{userID: user.ID}
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}

	emailChanged := form.Email != user.Email
	// Email and password are how the account is recovered, so changing either
	// takes the current password, not just a live session.
	if (emailChanged || form.Password != "") && !hash.Check(form.CurrentPassword, user.Password) {
		return i18n.Invalid(r, "current_password", "Enter your current password to change your email or password.")
	}
	values := db.Values{"name": form.Name, "email": form.Email}
	if emailChanged {
		values["email_verified_at"] = nil
	}
	oldAvatar := ""
	if user.Avatar != nil {
		oldAvatar = *user.Avatar
	}
	if form.Avatar != nil {
		path, err := form.Avatar.Store(r, tenancy.PublicDisk(r), tenancy.FilePath(r, "avatars"))
		if err != nil {
			return web.Fail(err)
		}
		values["avatar"] = path
	}
	if err := model.Update(r, user, values); err != nil {
		return web.Fail(err)
	}
	if form.Avatar != nil && oldAvatar != "" && oldAvatar != values["avatar"] {
		_ = tenancy.DeletePublic(r, oldAvatar)
	}
	if emailChanged {
		if err := mails.SendVerificationLink(r, user); err != nil {
			return web.Fail(err)
		}
	}
	// UpdatePassword keeps this session, re-signs its fingerprint, and ends
	// every other session plus remember-me cookies.
	if form.Password != "" {
		if err := auth.UpdatePassword(r, form.Password); err != nil {
			return web.Fail(err)
		}
		if err := actions.RevokeAPIAccess(r, user.ID); err != nil {
			return web.Fail(err)
		}
		if err := actions.EndOtherDevices(r, user.ID); err != nil {
			return web.Fail(err)
		}
	}
	i18n.Flash(r, "status", "Profile updated.")
	return web.Redirect(tenancy.Path(r, "/profile"))
}

func DestroyOtherSessions(r *web.Request) *web.Response {
	user := authz.User(r)
	if user == nil {
		return web.Fail(auth.ErrUnauthenticated)
	}
	if err := actions.RevokeSessions(r, user); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "Other sessions have been signed out.")
	return web.Redirect(tenancy.Path(r, "/profile"))
}

// AvatarURL returns a browser-usable URL for a stored avatar path.
func AvatarURL(r *web.Request, path *string) string {
	if path == nil {
		return ""
	}
	return tenancy.PublicURL(r, *path)
}
