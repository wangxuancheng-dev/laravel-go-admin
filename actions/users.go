// Package actions holds multi-step domain operations shared by handlers, seeders and commands.
package actions

import (
	"context"
	"errors"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"

	"app/internal/quota"
	"app/internal/softdelete"
	"app/models"
)

// EmailTakenMsg is shown when an email belongs to any user, including trash.
const EmailTakenMsg = "That email is already in use. If the account is in the trash, restore it or delete it forever first."

// EmailUnique rejects an email any user already has (alive or trashed).
func EmailUnique(ignoreUserID int64) model.UniqueRule[models.User] {
	unique := model.Unique[models.User]().Message(EmailTakenMsg)
	if ignoreUserID > 0 {
		return unique.Ignore(ignoreUserID)
	}
	return unique
}

type UserInput struct {
	Name     string
	Email    string
	Password string
	RoleIDs  []int64
	// DepartmentID is the department the user belongs to, if any.
	DepartmentID *int64
	// SkipVerify leaves email_verified_at null (self-registration).
	SkipVerify bool
	// Provider and ProviderID link a social sign-in account (create only).
	Provider   string
	ProviderID string
}

// ErrUserLimit is returned when the tenant's plan has no room for another user.
var ErrUserLimit = errors.New("the plan's user limit is reached")

// CheckUserLimit returns ErrUserLimit when one more user would pass the
// current tenant's plan limit. Users in the trash don't count.
func CheckUserLimit(ctx context.Context) error {
	if quota.Current(ctx)[quota.Users] <= 0 {
		return nil
	}
	count, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).Count(ctx)
	if err != nil {
		return err
	}
	if quota.Reached(ctx, quota.Users, int64(count)) {
		return ErrUserLimit
	}
	return nil
}

func CreateUser(ctx context.Context, in UserInput) (models.User, error) {
	hashed, err := hash.Make(ctx, in.Password)
	if err != nil {
		return models.User{}, err
	}

	user := models.User{
		Name:         in.Name,
		Email:        in.Email,
		Password:     hashed,
		DepartmentID: in.DepartmentID,
	}
	if !in.SkipVerify {
		now := date.Now(ctx)
		user.EmailVerifiedAt = &now
	}
	if in.Provider != "" {
		user.Provider, user.ProviderID = &in.Provider, &in.ProviderID
	}
	err = db.Transaction(ctx, func(ctx context.Context) error {
		if err := reserveUserSlot(ctx); err != nil {
			return err
		}
		if err := model.Create(ctx, &user); err != nil {
			return err
		}
		_, err := model.Sync(ctx, &user, "roles", in.RoleIDs)
		return err
	})
	return user, err
}

// WithUserSlot runs fn while holding the plan's users-cap lock, so restore
// cannot race a concurrent create past the limit.
func WithUserSlot(ctx context.Context, fn func(context.Context) error) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := reserveUserSlot(ctx); err != nil {
			return err
		}
		return fn(ctx)
	})
}

func reserveUserSlot(ctx context.Context) error {
	if quota.Current(ctx)[quota.Users] <= 0 {
		return nil
	}
	// Lock the identity stamp row so create/restore serialize under the cap.
	n, err := db.Table("tenant_identity").LockForUpdate().Count(ctx)
	if err != nil {
		return err
	}
	if n == 0 {
		return errors.New("tenant identity stamp is missing")
	}
	return CheckUserLimit(ctx)
}

// UpdateUser keeps the current password when in.Password is empty.
func UpdateUser(ctx context.Context, user *models.User, in UserInput) error {
	values := db.Values{"name": in.Name, "email": in.Email, "department_id": in.DepartmentID}
	if in.Password != "" {
		hashed, err := hash.Make(ctx, in.Password)
		if err != nil {
			return err
		}
		values["password"] = hashed
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Update(ctx, user, values); err != nil {
			return err
		}
		_, err := model.Sync(ctx, user, "roles", in.RoleIDs)
		return err
	})
}

// ForceDeleteUser removes a user for good. Their API clients go first: the
// api_clients foreign key nulls user_id on delete, which would turn each
// client into a service account that keeps its scopes with no user behind it.
func ForceDeleteUser(ctx context.Context, user *models.User) error {
	return db.Transaction(ctx, func(tx context.Context) error {
		if _, err := model.Query[models.APIClient]().Where("user_id", "=", user.ID).Delete(tx); err != nil {
			return err
		}
		return model.Delete(tx, user)
	})
}

// SetUserDisabled marks the account disabled or clears the flag. Callers that
// disable should also RevokeSessions so open browsers and API keys die now.
func SetUserDisabled(ctx context.Context, user *models.User, disabled bool) error {
	if disabled {
		now := date.Now(ctx).UTC()
		if err := model.Update(ctx, user, db.Values{"disabled_at": now}); err != nil {
			return err
		}
		user.DisabledAt = &now
		return nil
	}
	if err := model.Update(ctx, user, db.Values{"disabled_at": nil}); err != nil {
		return err
	}
	user.DisabledAt = nil
	return nil
}
