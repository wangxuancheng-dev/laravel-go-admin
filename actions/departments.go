package actions

import (
	"context"
	"errors"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/softdelete"
	"app/models"
)

var (
	// ErrDepartmentCycle is returned when a department would move under itself.
	ErrDepartmentCycle = errors.New("a department can't move under itself or one of its own")
	// ErrDepartmentInUse is returned when deleting a department that still has
	// sub-departments or users.
	ErrDepartmentInUse = errors.New("the department still has sub-departments or users")
)

type DepartmentInput struct {
	Name     string
	ParentID *int64
	Position int
}

func CreateDepartment(ctx context.Context, in DepartmentInput) (models.Department, error) {
	department := models.Department{Name: in.Name, ParentID: in.ParentID, Position: in.Position}
	err := db.Transaction(ctx, func(ctx context.Context) error {
		parent, err := parentOf(ctx, in.ParentID)
		if err != nil {
			return err
		}
		if err := model.Create(ctx, &department); err != nil {
			return err
		}
		return model.Update(ctx, &department, db.Values{"path": parent.ChildPath(department.ID)})
	})
	return department, err
}

// UpdateDepartment renames and reorders department and, when its parent
// changes, moves its whole subtree along.
func UpdateDepartment(ctx context.Context, department *models.Department, in DepartmentInput) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		parent, err := lockForMove(ctx, department, in.ParentID)
		if err != nil {
			return err
		}
		if strings.HasPrefix(parent.Path, department.Path) {
			return ErrDepartmentCycle
		}

		oldPath, newPath := department.Path, parent.ChildPath(department.ID)
		err = model.Update(ctx, department, db.Values{
			"name": in.Name, "parent_id": in.ParentID, "position": in.Position, "path": newPath,
		})
		if err != nil || oldPath == newPath {
			return err
		}

		descendants, err := model.Query[models.Department]().
			WhereLike("path", oldPath+"%", true).
			Where("id", "!=", department.ID).
			Get(ctx)
		if err != nil {
			return err
		}
		for _, child := range descendants {
			path := newPath + strings.TrimPrefix(child.Path, oldPath)
			if err := model.Update(ctx, &child, db.Values{"path": path}); err != nil {
				return err
			}
		}
		return nil
	})
}

// DeleteDepartment removes an empty department. Users in the trash who were
// in it are left without one.
func DeleteDepartment(ctx context.Context, department *models.Department) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		children, err := model.Query[models.Department]().Where("parent_id", "=", department.ID).Count(ctx)
		if err != nil {
			return err
		}
		members, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).
			Where("department_id", "=", department.ID).Count(ctx)
		if err != nil {
			return err
		}
		if children > 0 || members > 0 {
			return ErrDepartmentInUse
		}
		return model.Delete(ctx, department)
	})
}

// lockForMove locks department and its new parent, in one statement so two
// moves take the locks in the same order, and refreshes department's path:
// a move that committed meanwhile may have changed either, and checking a
// stale path could let two crossing moves build a cycle.
func lockForMove(ctx context.Context, department *models.Department, parentID *int64) (models.Department, error) {
	ids := []int64{department.ID}
	if parentID != nil {
		ids = append(ids, *parentID)
	}
	locked, err := model.Query[models.Department]().WhereIn("id", ids).OrderBy("id").LockForUpdate().Get(ctx)
	if err != nil {
		return models.Department{}, err
	}
	parent := models.Department{Path: "/"}
	for _, d := range locked {
		if d.ID == department.ID {
			department.Path = d.Path
		}
		if parentID != nil && d.ID == *parentID {
			parent = d
		}
	}
	// The parent went away since validation; Find reports it as a 404.
	if parentID != nil && parent.ID == 0 {
		return model.Find[models.Department](ctx, *parentID)
	}
	return parent, nil
}

// parentOf loads the parent department, or a root with path "/" for none.
func parentOf(ctx context.Context, id *int64) (models.Department, error) {
	if id == nil {
		return models.Department{Path: "/"}, nil
	}
	return model.Find[models.Department](ctx, *id)
}
