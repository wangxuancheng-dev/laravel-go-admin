package roles

import (
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/authz"
	"app/internal/i18n"
	"app/internal/module"
	"app/internal/queryutil"
	"app/internal/softdelete"
	"app/internal/tenancy"
	"app/models"
	"app/oplog"
)

type RoleForm struct {
	Name          string  `json:"name"`
	Slug          string  `json:"slug" transform:"lowercase"`
	Description   *string `json:"description"`
	DataScope     string  `json:"data_scope"`
	PermissionIDs []int64 `json:"permission_ids"`
	role          models.Role
}

func (f *RoleForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(100)),
		rule.Field(&f.Slug,
			rule.Required,
			rule.Max(100),
			rule.Regex(`^[a-z0-9]+([-_][a-z0-9]+)*$`),
			rule.When(f.role.IsAdmin(), rule.In(models.AdminRole)),
			softdelete.Unique[models.Role]().Ignore(f.role.ID),
		),
		rule.Field(&f.Description, rule.Max(255)),
		rule.Field(&f.DataScope, rule.In(append([]string{""}, models.DataScopes...)...)),
		rule.Field(&f.PermissionIDs, rule.Max(200), rule.Each(model.Exists[models.Permission]()).Label("permission #:position")),
	)
}

func (f *RoleForm) input() actions.RoleInput {
	return actions.RoleInput{Name: f.Name, Slug: f.Slug, Description: f.Description, DataScope: f.DataScope, PermissionIDs: f.PermissionIDs}
}

type IndexQuery struct {
	Trash bool   `json:"trash"`
	Q     string `json:"q"`
	Sort  string `json:"sort"`
	Dir   string `json:"dir"`
}

func (q *IndexQuery) Rules() validation.Rules {
	return validation.For(q, rule.Field(&q.Q, rule.Max(100)))
}

func Index(r *web.Request) *web.Response {
	q, err := r.Query[IndexQuery]()
	if err != nil {
		return web.Fail(err)
	}
	scope := softdelete.Alive[models.Role]
	if q.Trash {
		scope = softdelete.OnlyTrashed[models.Role]
	}
	query := model.Query[models.Role]().Scope(scope).With("permissions")
	if term := strings.TrimSpace(q.Q); term != "" {
		pattern := "%" + queryutil.EscapeLike(term) + "%"
		query = query.WhereGroup(func(g *model.Builder[models.Role]) *model.Builder[models.Role] {
			return g.WhereLike("name", pattern, false).OrWhereLike("slug", pattern, false)
		})
	}
	sort := queryutil.SortBy(q.Sort, q.Dir, queryutil.Sort{Column: "id", Dir: "asc"}, "id", "name", "slug", "created_at")
	roles, err := queryutil.ApplySort(query, sort).Limit(500).Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("admin/roles/Index", inertia.Props{
		"roles": roles,
		"trash": q.Trash,
		"q":     strings.TrimSpace(q.Q),
		"sort":  sort.Column,
		"dir":   sort.Dir,
	})
}

func Create(r *web.Request) *web.Response {
	return form(r, nil)
}

func Store(r *web.Request) *web.Response {
	var form RoleForm
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}
	if res := checkPermissions(r, nil, form.PermissionIDs); res != nil {
		return res
	}
	if res := checkDataScope(r, nil, form.DataScope); res != nil {
		return res
	}

	if _, err := actions.CreateRole(r, form.input()); err != nil {
		return web.Fail(err)
	}

	i18n.Flash(r, "status", "Role created.")
	return web.Redirect(tenancy.Path(r, "/roles"))
}

func Edit(r *web.Request) *web.Response {
	role, err := manageable(r)
	if err != nil {
		return web.Fail(err)
	}
	return form(r, &role)
}

func Update(r *web.Request) *web.Response {
	role, err := manageable(r)
	if err != nil {
		return web.Fail(err)
	}

	form := RoleForm{role: role}
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}
	if res := checkPermissions(r, &role, form.PermissionIDs); res != nil {
		return res
	}
	if res := checkDataScope(r, &role, form.DataScope); res != nil {
		return res
	}

	beforePerms := make([]int64, 0, len(role.Permissions))
	for _, p := range role.Permissions {
		beforePerms = append(beforePerms, p.ID)
	}
	before := map[string]any{"name": role.Name, "slug": role.Slug, "data_scope": role.Scope(), "permission_ids": beforePerms}

	if err := actions.UpdateRole(r, &role, form.input()); err != nil {
		return web.Fail(err)
	}

	oplog.SetChanges(r, before, map[string]any{
		"name": form.Name, "slug": form.Slug, "data_scope": form.DataScope, "permission_ids": form.PermissionIDs,
	})
	i18n.Flash(r, "status", "Role updated.")
	return web.Redirect(tenancy.Path(r, "/roles"))
}

func Destroy(r *web.Request) *web.Response {
	role, err := manageable(r)
	if err != nil {
		return web.Fail(err)
	}

	if err := auth.Authorize(r, models.DeleteRole(&role)); err != nil {
		return web.Fail(err)
	}
	if err := softdelete.Delete(r, &role); err != nil {
		return web.Fail(err)
	}

	i18n.Flash(r, "status", "Role moved to trash.")
	return web.Redirect(tenancy.Path(r, "/roles"))
}

// manageable loads the route's role with permissions. Only an admin may edit
// the admin role or a role with permissions they don't hold themselves.
func manageable(r *web.Request) (models.Role, error) {
	role, err := model.Query[models.Role]().Scope(softdelete.Alive[models.Role]).FromRoute(r, "role")
	if err != nil {
		return role, err
	}
	role, err = model.Query[models.Role]().Scope(softdelete.Alive[models.Role]).With("permissions").Find(r, role.ID)
	if err != nil {
		return role, err
	}
	if !authz.User(r).CanGrantRole(role) {
		return role, auth.Deny("You can only manage roles whose permissions you hold.")
	}
	return role, nil
}

// checkPermissions refuses permissions the acting user doesn't hold; ones the
// role already has don't count.
func checkPermissions(r *web.Request, role *models.Role, ids []int64) *web.Response {
	actor := authz.User(r)
	if actor.IsAdmin() || len(ids) == 0 {
		return nil
	}
	held := map[int64]bool{}
	if role != nil {
		for _, permission := range role.Permissions {
			held[permission.ID] = true
		}
	}

	permissions, err := model.Query[models.Permission]().WhereIn("id", ids).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	for _, permission := range permissions {
		if !held[permission.ID] && !actor.HasPermission(permission.Slug) {
			return i18n.Invalid(r, "permission_ids", "You can't grant a permission you don't have: :permission.", "permission", permission.Name)
		}
	}
	return nil
}

// checkDataScope refuses a data scope broader than the actor's own; the one
// the role already has may stay.
func checkDataScope(r *web.Request, role *models.Role, scope string) *web.Response {
	if scope == "" || (role != nil && role.Scope() == scope) {
		return nil
	}
	if !authz.User(r).CanGrantScope(scope) {
		return i18n.Invalid(r, "data_scope", "You can't give a role a data scope broader than your own.")
	}
	return nil
}

func form(r *web.Request, role *models.Role) *web.Response {
	permissions, err := model.Query[models.Permission]().WhereIn("slug", module.PermissionSlugs(r, tenancy.ScopeOf(r))).OrderBy("group").OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	// Departments, and so data scopes, exist in the tenant console only.
	var scopes []string
	if tenancy.ScopeOf(r) == module.Tenant {
		scopes = models.DataScopes
	}
	return inertia.Render("admin/roles/Form", inertia.Props{"role": role, "permissions": permissions, "data_scopes": scopes})
}
