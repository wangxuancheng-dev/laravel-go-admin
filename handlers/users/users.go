package users

import (
	"errors"

	"slices"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/authz"
	"app/events"
	"app/internal/loginsec"
	"app/internal/pwned"
	"app/internal/queryutil"
	"app/internal/quota"
	"app/internal/softdelete"
	"app/internal/tenancy"
	"app/models"
)

type UserForm struct {
	Name     string  `json:"name"`
	Email    string  `json:"email" transform:"lowercase"`
	Password string  `json:"password"`
	RoleIDs  []int64 `json:"role_ids"`
	userID   int64
}

func (f *UserForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(100)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(150), softdelete.Unique[models.User]().Ignore(f.userID)),
		rule.Field(&f.Password, rule.When(f.userID == 0, rule.Required), rule.Password, loginsec.MinLength, pwned.NotBreached, hash.Password),
		rule.Field(&f.RoleIDs, rule.Max(20), rule.Each(softdelete.Exists[models.Role]())),
	)
}

func (f *UserForm) input() actions.UserInput {
	return actions.UserInput{Name: f.Name, Email: f.Email, Password: f.Password, RoleIDs: f.RoleIDs}
}

type IndexQuery struct {
	Trash  bool   `json:"trash"`
	Q      string `json:"q"`
	RoleID int64  `json:"role_id"`
	Online bool   `json:"online"`
	Status string `json:"status"`
}

func (q *IndexQuery) Rules() validation.Rules {
	return validation.For(q,
		rule.Field(&q.Q, rule.Max(100)),
		rule.Field(&q.Status, rule.In("", "enabled", "disabled")),
	)
}

func Index(r *web.Request) *web.Response {
	q, err := r.Query[IndexQuery]()
	if err != nil {
		return web.Fail(err)
	}
	users, err := listUsers(r, q).Paginate(r, queryutil.Page(r, 15))
	if err != nil {
		return web.Fail(err)
	}
	roles, err := model.Query[models.Role]().Scope(softdelete.Alive[models.Role]).OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("admin/users/Index", inertia.Props{
		"users":        users.WithQueryString(),
		"trash":        q.Trash,
		"q":            strings.TrimSpace(q.Q),
		"role_id":      q.RoleID,
		"online":       q.Online,
		"status":       q.Status,
		"online_since": actions.OnlineSince(r),
		"roles":        roles,
		"user_limit":   userLimit(r),
	})
}

// userLimitProp is how many of the plan's users the tenant has used.
type userLimitProp struct {
	Used  int64 `json:"used"`
	Limit int64 `json:"limit"`
}

// userLimit is how many of the plan's users the tenant has, or nil when the
// plan sets no limit. A pointer (not a typed nil map) so json/v2 encodes
// absence as null instead of {}.
func userLimit(r *web.Request) *userLimitProp {
	limit := quota.Current(r)[quota.Users]
	if limit <= 0 {
		return nil
	}
	used, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).Count(r)
	if err != nil {
		return nil
	}
	return &userLimitProp{Used: int64(used), Limit: int64(limit)}
}

func listUsers(r *web.Request, q IndexQuery) *model.Builder[models.User] {
	scope := softdelete.Alive[models.User]
	if q.Trash {
		scope = softdelete.OnlyTrashed[models.User]
	}
	query := model.Query[models.User]().Scope(scope).With("roles").OrderByDesc("id")
	if term := strings.TrimSpace(q.Q); term != "" {
		pattern := queryutil.EscapeLike(term) + "%"
		query = query.WhereGroup(func(g *model.Builder[models.User]) *model.Builder[models.User] {
			return g.WhereLike("name", pattern, false).OrWhereLike("email", pattern, false)
		})
	}
	if q.RoleID > 0 {
		query = query.WhereRelationEq("roles", "id", q.RoleID)
	}
	if q.Online {
		query = query.Where("last_active_at", ">=", actions.OnlineSince(r))
	}
	switch q.Status {
	case "enabled":
		query = query.WhereNull("disabled_at")
	case "disabled":
		query = query.WhereNotNull("disabled_at")
	}
	return query
}

func Create(r *web.Request) *web.Response {
	if res := refuseOverLimit(r); res != nil {
		return res
	}
	return form(r, nil)
}

// refuseOverLimit sends the admin back to the list when the plan has no room
// for another user.
func refuseOverLimit(r *web.Request) *web.Response {
	err := actions.CheckUserLimit(r)
	if errors.Is(err, actions.ErrUserLimit) {
		inertia.Flash(r, "error", "Your plan's user limit is reached. Upgrade or remove a user first.")
		return web.Redirect(tenancy.Path(r, "/users"))
	}
	if err != nil {
		return web.Fail(err)
	}
	return nil
}

func Store(r *web.Request) *web.Response {
	var form UserForm
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}
	if res := checkRoles(r, nil, form.RoleIDs); res != nil {
		return res
	}

	if res := refuseOverLimit(r); res != nil {
		return res
	}
	created, err := actions.CreateUser(r, form.input())
	if err != nil {
		return web.Fail(err)
	}
	events.Publish(r, events.UserCreated{UserID: created.ID, Email: created.Email, Name: created.Name})

	inertia.Flash(r, "status", "User created.")
	return web.Redirect(tenancy.Path(r, "/users"))
}

func Edit(r *web.Request) *web.Response {
	user, err := manageable(r)
	if err != nil {
		return web.Fail(err)
	}
	return form(r, &user)
}

func Update(r *web.Request) *web.Response {
	user, err := manageable(r)
	if err != nil {
		return web.Fail(err)
	}

	form := UserForm{userID: user.ID}
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}
	if res := checkRoles(r, &user, form.RoleIDs); res != nil {
		return res
	}

	if err := actions.UpdateUser(r, &user, form.input()); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "status", "User updated.")
	return web.Redirect(tenancy.Path(r, "/users"))
}

func Destroy(r *web.Request) *web.Response {
	user, err := manageable(r)
	if err != nil {
		return web.Fail(err)
	}

	if err := auth.Authorize(r, models.DeleteUser(&user)); err != nil {
		return web.Fail(err)
	}
	if err := softdelete.Delete(r, &user); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "status", "User moved to trash.")
	return web.Redirect(tenancy.Path(r, "/users"))
}

// manageable loads the route's user with roles.permissions, refusing anyone
// the actor may not manage.
func manageable(r *web.Request) (models.User, error) {
	user, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).FromRoute(r, "user")
	if err != nil {
		return user, err
	}
	user, err = model.Query[models.User]().Scope(softdelete.Alive[models.User]).With("roles.permissions").Find(r, user.ID)
	if err != nil {
		return user, err
	}
	if !authz.User(r).CanManage(&user) {
		return user, auth.Deny("You can't manage a user who holds permissions you don't.")
	}
	return user, nil
}

// checkRoles refuses roles the acting user may not grant. Roles target already
// has don't count, so a non-admin can edit a user without dropping their roles.
func checkRoles(r *web.Request, target *models.User, roleIDs []int64) *web.Response {
	actor := authz.User(r)
	held := map[int64]bool{}
	if target != nil {
		for _, role := range target.Roles {
			held[role.ID] = true
		}
	}
	var added []int64
	for _, id := range roleIDs {
		if !held[id] {
			added = append(added, id)
		}
	}

	if len(added) > 0 {
		roles, err := model.Query[models.Role]().Scope(softdelete.Alive[models.Role]).With("permissions").WhereIn("id", added).Get(r)
		if err != nil {
			return web.Fail(err)
		}
		for _, role := range roles {
			if !actor.CanGrantRole(role) {
				return web.Invalid("role_ids", "You can't grant the "+role.Name+" role.")
			}
		}
	}

	if target != nil && target.ID == actor.ID {
		for _, role := range target.Roles {
			if role.IsAdmin() && !slices.Contains(roleIDs, role.ID) {
				return web.Invalid("role_ids", "You can't remove your own administrator role.")
			}
		}
	}
	return nil
}

func form(r *web.Request, user *models.User) *web.Response {
	roles, err := model.Query[models.Role]().Scope(softdelete.Alive[models.Role]).OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("admin/users/Form", inertia.Props{"user": user, "roles": roles})
}
