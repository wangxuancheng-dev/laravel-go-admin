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

type UserInput struct {
	Name     string
	Email    string
	Password string
	RoleIDs  []int64
	// SkipVerify leaves email_verified_at null (self-registration).
	SkipVerify bool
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
	if err := CheckUserLimit(ctx); err != nil {
		return models.User{}, err
	}
	hashed, err := hash.Make(ctx, in.Password)
	if err != nil {
		return models.User{}, err
	}

	user := models.User{
		Name:     in.Name,
		Email:    in.Email,
		Password: hashed,
	}
	if !in.SkipVerify {
		now := date.Now(ctx)
		user.EmailVerifiedAt = &now
	}
	err = db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Create(ctx, &user); err != nil {
			return err
		}
		_, err := model.Sync(ctx, &user, "roles", in.RoleIDs)
		return err
	})
	return user, err
}

// UpdateUser keeps the current password when in.Password is empty.
func UpdateUser(ctx context.Context, user *models.User, in UserInput) error {
	values := db.Values{"name": in.Name, "email": in.Email}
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
