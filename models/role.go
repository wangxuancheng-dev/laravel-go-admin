package models

import (
	"context"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/model"
)

// AdminRole is granted every permission and can't be renamed or deleted.
const AdminRole = "admin"

type Role struct {
	ID          int64        `json:"id"`
	Name        string       `json:"name"`
	Slug        string       `json:"slug"`
	Description *string      `json:"description"`
	DataScope   string       `json:"data_scope"`
	CreatedAt   time.Time    `json:"created_at"`
	UpdatedAt   time.Time    `json:"updated_at"`
	DeletedAt   *time.Time   `json:"deleted_at,omitempty"`
	Users       []User       `json:"users,omitzero" model:"belongs_to_many,scope=Active"`
	Permissions []Permission `json:"permissions,omitzero" model:"belongs_to_many"`
}

// Active keeps roles that have not been soft-deleted.
func (Role) Active(q *model.Builder[Role]) *model.Builder[Role] {
	return q.WhereNull("deleted_at")
}

func (r Role) IsAdmin() bool {
	return r.Slug == AdminRole
}

// Scope is the role's data scope; the admin role always sees everything.
func (r Role) Scope() string {
	if r.IsAdmin() || r.DataScope == "" {
		return DataScopeAll
	}
	return r.DataScope
}

func DeleteRole(role *Role) auth.Ability[User] {
	return func(_ context.Context, _ *User) error {
		if role.IsAdmin() {
			return auth.Deny("The administrator role can't be deleted.")
		}
		return nil
	}
}

func RestoreRole(role *Role) auth.Ability[User] {
	return DeleteRole(role)
}

func ForceDeleteRole(role *Role) auth.Ability[User] {
	return DeleteRole(role)
}
