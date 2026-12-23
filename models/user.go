package models

import (
	"context"
	"strconv"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/crypt"
	"go.laravel.com/mail"
	"go.laravel.com/model"
)

type User struct {
	ID                     int64                      `json:"id"`
	Name                   string                     `json:"name"`
	Email                  string                     `json:"email"`
	Avatar                 *string                    `json:"avatar"`
	Locale                 *string                    `json:"-"` // console language; jobs write mail in it
	Theme                  *string                    `json:"-"` // light, dark or system; nil follows the browser
	Accent                 *string                    `json:"-"` // a settings.BrandColors id or "neutral"; nil follows the workspace
	Timezone               *string                    `json:"-"` // nil follows the workspace default
	EmailVerifiedAt        *time.Time                 `json:"email_verified_at"`
	Password               string                     `json:"-"`
	RememberToken          *string                    `json:"-"`
	SessionVersion         int                        `json:"-"`
	TwoFactorSecret        *crypt.Encrypted[string]   `json:"-"`
	TwoFactorRecoveryCodes *crypt.Encrypted[[]string] `json:"-"`
	TwoFactorConfirmedAt   *time.Time                 `json:"two_factor_confirmed_at"`
	LastActiveAt           *time.Time                 `json:"last_active_at"`
	DisabledAt             *time.Time                 `json:"disabled_at,omitempty"`
	DepartmentID           *int64                     `json:"department_id"`
	Provider               *string                    `json:"provider,omitempty"`
	ProviderID             *string                    `json:"-"`
	CreatedAt              time.Time                  `json:"created_at"`
	UpdatedAt              time.Time                  `json:"updated_at"`
	DeletedAt              *time.Time                 `json:"deleted_at,omitempty"`
	Roles                  []Role                     `json:"roles,omitzero" model:"belongs_to_many,scope=Active"`
	Department             *Department                `json:"department,omitzero" model:"belongs_to"`
}

// Active keeps users that have not been soft-deleted.
func (User) Active(q *model.Builder[User]) *model.Builder[User] {
	return q.WhereNull("deleted_at")
}

// PreferredLocale is the language the user last read the console in, which
// the mailer writes their email in; "" before they have.
func (u User) PreferredLocale() string {
	if u.Locale == nil {
		return ""
	}
	return *u.Locale
}

func (u User) AuthIdentifier() string {
	return strconv.FormatInt(u.ID, 10)
}

func (u User) AuthPassword() string {
	return u.Password
}

func (u User) AuthRememberToken() string {
	if u.RememberToken == nil {
		return ""
	}
	return *u.RememberToken
}

func (u User) HasVerifiedEmail() bool {
	return u.EmailVerifiedAt != nil
}

func (u User) EmailForVerification() string {
	return u.Email
}

// Users finds accounts for auth, skipping soft-deleted and disabled rows.
type Users struct {
	auth.ModelUsers[User]
}

func (Users) Find(ctx context.Context, id string) (*User, error) {
	user, err := model.Query[User]().WhereNull("deleted_at").WhereNull("disabled_at").Find(ctx, id)
	return auth.Found(&user, err)
}

func (Users) FindForLogin(ctx context.Context, email string) (*User, error) {
	user, err := model.Query[User]().WhereNull("deleted_at").WhereNull("disabled_at").Where("email", "=", email).First(ctx)
	return auth.Found(&user, err)
}

func (u Users) FindByEmail(ctx context.Context, email string) (*User, error) {
	return u.FindForLogin(ctx, email)
}

// IsDisabled reports whether an admin has disabled this account.
func (u *User) IsDisabled() bool {
	return u != nil && u.DisabledAt != nil
}

// HasTwoFactor reports whether the user finished enabling TOTP.
func (u *User) HasTwoFactor() bool {
	return u != nil && u.TwoFactorConfirmedAt != nil && u.TwoFactorSecret != nil && u.TwoFactorSecret.Value != ""
}

func CurrentUser(ctx context.Context) *User {
	return auth.User[User](ctx)
}

func (u User) MailAddress() mail.Address {
	return mail.Address{Name: u.Name, Email: u.Email}
}

// NotificationUserID routes in-app notifications to this account.
func (u User) NotificationUserID() int64 {
	return u.ID
}

// IsAdmin and HasPermission read the user's loaded roles.permissions.
func (u *User) IsAdmin() bool {
	for _, role := range u.Roles {
		if role.IsAdmin() {
			return true
		}
	}
	return false
}

func (u *User) HasPermission(slug string) bool {
	if u.IsAdmin() {
		return true
	}
	for _, role := range u.Roles {
		for _, permission := range role.Permissions {
			if permission.Slug == slug {
				return true
			}
		}
	}
	return false
}

func (u *User) PermissionSlugs() []string {
	seen := map[string]bool{}
	slugs := []string{}
	for _, role := range u.Roles {
		for _, permission := range role.Permissions {
			if !seen[permission.Slug] {
				seen[permission.Slug] = true
				slugs = append(slugs, permission.Slug)
			}
		}
	}
	return slugs
}

// DataScope is the broadest data scope among the user's roles, or self
// without any.
func (u *User) DataScope() string {
	scope := DataScopeSelf
	for _, role := range u.Roles {
		if DataScopeRank(role.Scope()) > DataScopeRank(scope) {
			scope = role.Scope()
		}
	}
	return scope
}

// The checks below take the acting user with roles.permissions loaded
// (authz.User), so a user can never hand out more than they hold.

// CanManage reports whether u may edit or delete target. Admins may touch
// anyone; others may only manage accounts whose every permission they hold
// and who see no more data than they do, so users.manage alone cannot take
// over a security.manage operator.
func (u *User) CanManage(target *User) bool {
	if u.IsAdmin() {
		return true
	}
	if target.IsAdmin() || DataScopeRank(target.DataScope()) > DataScopeRank(u.DataScope()) {
		return false
	}
	for _, slug := range target.PermissionSlugs() {
		if !u.HasPermission(slug) {
			return false
		}
	}
	return true
}

// CanGrantRole reports whether u may give role to someone: an admin may grant
// any role; others only roles whose permissions they hold and whose data
// scope is no broader than theirs, never admin.
func (u *User) CanGrantRole(role Role) bool {
	if u.IsAdmin() {
		return true
	}
	if role.IsAdmin() || !u.CanGrantScope(role.Scope()) {
		return false
	}
	for _, permission := range role.Permissions {
		if !u.HasPermission(permission.Slug) {
			return false
		}
	}
	return true
}

// CanGrantScope reports whether u may give a role this data scope: none
// broader than their own.
func (u *User) CanGrantScope(scope string) bool {
	return DataScopeRank(scope) <= DataScopeRank(u.DataScope())
}

func DeleteUser(target *User) auth.Ability[User] {
	return func(_ context.Context, user *User) error {
		if user.ID == target.ID {
			return auth.Deny("You can't delete your own account.")
		}
		return nil
	}
}

func RestoreUser(target *User) auth.Ability[User] {
	return DeleteUser(target)
}

func ForceDeleteUser(target *User) auth.Ability[User] {
	return DeleteUser(target)
}

func DisableUser(target *User) auth.Ability[User] {
	return func(_ context.Context, user *User) error {
		if user.ID == target.ID {
			return auth.Deny("You can't disable your own account.")
		}
		return nil
	}
}

func EnableUser(target *User) auth.Ability[User] {
	return DisableUser(target)
}
