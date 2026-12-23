package departments

import (
	"errors"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/authz"
	"app/internal/i18n"
	"app/internal/softdelete"
	"app/models"
)

type DepartmentForm struct {
	Name     string `json:"name"`
	ParentID *int64 `json:"parent_id"`
	Position int    `json:"position"`
}

func (f *DepartmentForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(100), rule.Regex(`\S`)),
		rule.Field(&f.ParentID, model.Exists[models.Department]()),
		rule.Field(&f.Position, rule.Min(0), rule.Max(100000)),
	)
}

func (f *DepartmentForm) input() actions.DepartmentInput {
	return actions.DepartmentInput{Name: strings.TrimSpace(f.Name), ParentID: f.ParentID, Position: f.Position}
}

// Index lists the departments the actor's data scope covers, with how many
// users each holds.
func Index(r *web.Request) *web.Response {
	departments, err := List(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("admin/departments/Index", inertia.Props{"departments": departments})
}

// List is every department the actor may see, in tree order within each parent.
func List(r *web.Request) ([]models.Department, error) {
	return model.Query[models.Department]().
		Scope(authz.Departments(r)).
		WithCountWhere("users", softdelete.Alive[models.User]).
		OrderBy("position").
		OrderBy("id").
		Get(r)
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[DepartmentForm]()
	if err != nil {
		return web.Fail(err)
	}
	if res := checkParent(r, form.ParentID); res != nil {
		return res
	}
	if _, err := actions.CreateDepartment(r, form.input()); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "Department created.")
	return web.Back()
}

func Update(r *web.Request) *web.Response {
	department, err := model.Query[models.Department]().Scope(authz.Departments(r)).FromRoute(r, "department")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[DepartmentForm]()
	if err != nil {
		return web.Fail(err)
	}
	if !sameParent(department.ParentID, form.ParentID) {
		if res := checkParent(r, form.ParentID); res != nil {
			return res
		}
	}

	err = actions.UpdateDepartment(r, &department, form.input())
	if errors.Is(err, actions.ErrDepartmentCycle) {
		return i18n.Invalid(r, "parent_id", "A department can't move under itself or one of its own.")
	}
	if err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "Department updated.")
	return web.Back()
}

func Destroy(r *web.Request) *web.Response {
	department, err := model.Query[models.Department]().Scope(authz.Departments(r)).FromRoute(r, "department")
	if err != nil {
		return web.Fail(err)
	}
	err = actions.DeleteDepartment(r, &department)
	if errors.Is(err, actions.ErrDepartmentInUse) {
		i18n.Flash(r, "error", "Move its sub-departments and users elsewhere before deleting it.")
		return web.Back()
	}
	if err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "Department deleted.")
	return web.Back()
}

// checkParent refuses a parent outside the actor's data scope; only someone
// who sees every department may add one at the top level, and only someone
// who also sees the departments under their own may add those.
func checkParent(r *web.Request, parentID *int64) *web.Response {
	scope := authz.User(r).DataScope()
	if parentID == nil {
		if scope != models.DataScopeAll {
			return i18n.Invalid(r, "parent_id", "Choose a parent department.")
		}
		return nil
	}
	if scope != models.DataScopeAll && scope != models.DataScopeDepartmentTree {
		return i18n.Invalid(r, "parent_id", "You can only add departments inside your own.")
	}
	parent, err := model.Find[models.Department](r, *parentID)
	if err != nil {
		return web.Fail(err)
	}
	if !authz.CanAssignDepartment(r, parent) {
		return i18n.Invalid(r, "parent_id", "You can only add departments inside your own.")
	}
	return nil
}

func sameParent(a, b *int64) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
