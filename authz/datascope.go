package authz

import (
	"context"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/module"
	"app/internal/tenancy"
	"app/models"
)

// Visible limits a query to the rows the actor's data scope covers, judged by
// ownerColumn, the id of the user a row belongs to ("id" for users
// themselves). Everyone sees their own rows. Departments exist only in the
// tenant console, so the platform console and service accounts see every row.
//
//	model.Query[Task]().Scope(authz.Visible[Task](r, "user_id"))
func Visible[T any](ctx context.Context, ownerColumn string) func(*model.Builder[T]) *model.Builder[T] {
	return func(q *model.Builder[T]) *model.Builder[T] {
		if IsService(ctx) || tenancy.ScopeOf(ctx) == module.Platform {
			return q
		}
		user := User(ctx)
		if user == nil {
			return q.Where(ownerColumn, "=", 0)
		}
		members := departmentMembers(user)
		if members == nil {
			if user.DataScope() == models.DataScopeAll {
				return q
			}
			return q.Where(ownerColumn, "=", user.ID)
		}
		return q.WhereGroup(func(g *model.Builder[T]) *model.Builder[T] {
			return g.Where(ownerColumn, "=", user.ID).OrWhereGroup(func(h *model.Builder[T]) *model.Builder[T] {
				return h.WhereIn(ownerColumn, members)
			})
		})
	}
}

// departmentMembers selects the ids of the users in the departments the
// user's data scope covers, or nil when it covers every user or only their own.
func departmentMembers(user *models.User) *db.Query {
	if !inDepartment(user) {
		return nil
	}
	switch user.DataScope() {
	case models.DataScopeDepartment:
		return db.Table("users").Select("id").WhereEq("department_id", user.Department.ID)
	case models.DataScopeDepartmentTree:
		subtree := db.Table("departments").Select("id").WhereLike("path", user.Department.Path+"%", true)
		return db.Table("users").Select("id").WhereIn("department_id", subtree)
	}
	return nil
}

// Departments limits a department query to the ones the actor may put users
// in and filter by: every department with an unlimited scope, their own
// subtree with department_tree, and only their own otherwise.
func Departments(ctx context.Context) func(*model.Builder[models.Department]) *model.Builder[models.Department] {
	return func(q *model.Builder[models.Department]) *model.Builder[models.Department] {
		if IsService(ctx) || tenancy.ScopeOf(ctx) == module.Platform {
			return q
		}
		user := User(ctx)
		if user == nil {
			return q.Where("id", "=", 0)
		}
		switch scope := user.DataScope(); {
		case scope == models.DataScopeAll:
			return q
		case !inDepartment(user):
			return q.Where("id", "=", 0)
		case scope == models.DataScopeDepartmentTree:
			return q.WhereLike("path", user.Department.Path+"%", true)
		default:
			return q.Where("id", "=", user.Department.ID)
		}
	}
}

// CanAssignDepartment reports whether the actor may put a user in department.
func CanAssignDepartment(ctx context.Context, department models.Department) bool {
	if IsService(ctx) || tenancy.ScopeOf(ctx) == module.Platform {
		return true
	}
	user := User(ctx)
	if user == nil {
		return false
	}
	switch scope := user.DataScope(); {
	case scope == models.DataScopeAll:
		return true
	case !inDepartment(user):
		return false
	case scope == models.DataScopeDepartmentTree:
		return strings.HasPrefix(department.Path, user.Department.Path)
	default:
		return department.ID == user.Department.ID
	}
}

// inDepartment reports whether the user's department is loaded with its
// path; without one a path prefix would match every department.
func inDepartment(user *models.User) bool {
	return user.Department != nil && user.Department.Path != ""
}
