package approvals

import (
	"context"
	"errors"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/authz"
	"app/internal/i18n"
	"app/internal/module"
	"app/internal/queryutil"
	"app/internal/tenancy"
	"app/modules/settings"
	"app/oplog"
)

type row struct {
	Approval
	Label   string `json:"label"`
	Summary string `json:"summary"`
	Error   string `json:"error"`
	Mine    bool   `json:"mine"`
}

func showMenu(ctx context.Context) bool {
	if authz.User(ctx) == nil || len(allowed(ctx)) == 0 {
		return false
	}
	required, _ := Required(ctx)
	return required
}

// Index lists the requests for actions the user may take: those waiting
// first, then the newest.
func Index(r *web.Request) *web.Response {
	can := allowed(r)
	names := make([]string, len(can))
	labels := map[string]string{}
	for i, a := range can {
		names[i], labels[a.Name] = a.Name, a.Label.In(r)
	}
	page, err := model.Query[Approval]().
		WhereIn("action", names).
		OrderByRaw("CASE WHEN status = 'pending' THEN 0 ELSE 1 END").
		OrderByDesc("id").
		Paginate(r, queryutil.Page(r, 20))
	if err != nil {
		return web.Fail(err)
	}
	me := authz.User(r).ID
	return inertia.Render("admin/approvals/Index", inertia.Props{
		"items": page.WithQueryString().Map(func(a Approval) row {
			return row{Approval: a, Label: labels[a.Action], Summary: a.Summary.In(r), Error: a.Error.In(r), Mine: a.RequesterID == me}
		}),
		"impersonating": impersonating(r),
	})
}

func impersonating(r *web.Request) bool { return r.Session().Get("impersonating") != nil }

// ApprovalStore carries out another person's request.
func ApprovalStore(r *web.Request) *web.Response {
	return decide(r, true)
}

// RejectionStore turns down another person's request.
func RejectionStore(r *web.Request) *web.Response {
	return decide(r, false)
}

func decide(r *web.Request, ok bool) *web.Response {
	req, action, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	user := authz.User(r)
	switch {
	// Signed in as someone else, one person could be both.
	case impersonating(r):
		err = i18n.NewError("You can't decide requests while signed in as someone else.")
	case req.RequesterID == user.ID:
		err = i18n.NewError("Someone else has to decide your own request.")
	case ok:
		err = approve(r, action, req, user)
	default:
		err = reject(r, req, user)
	}
	switch {
	case err != nil:
		flashFailure(r, err)
	case ok:
		i18n.Flash(r, "status", "Approved and carried out.")
	default:
		i18n.Flash(r, "status", "Request rejected.")
	}
	return web.Redirect(tenancy.Path(r, "/approvals"))
}

// Destroy withdraws the user's own request.
func Destroy(r *web.Request) *web.Response {
	req, _, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	user := authz.User(r)
	if req.RequesterID != user.ID {
		return web.Abort(403)
	}
	if err := claim(r, &req, StatusCancelled, user); err != nil {
		flashFailure(r, err)
	} else {
		i18n.Flash(r, "status", "Request cancelled.")
	}
	return web.Redirect(tenancy.Path(r, "/approvals"))
}

// find loads the route's request, which is missing to anyone who may not take
// its action.
func find(r *web.Request) (Approval, Action, error) {
	req, err := model.FromRoute[Approval](r, "approval")
	if err != nil {
		return req, Action{}, err
	}
	can := allowed(r)
	i := slices.IndexFunc(can, func(a Action) bool { return a.Name == req.Action })
	if i < 0 {
		return req, Action{}, &db.NotFoundError{}
	}
	return req, can[i], nil
}

func flashFailure(r *web.Request, err error) {
	if refused, ok := errors.AsType[*i18n.Error](err); ok {
		i18n.FlashText(r, "error", refused.Text)
		return
	}
	i18n.Flash(r, "error", "Couldn't carry out the request: :detail", "detail", err.Error())
}

var settingsSection = module.Section{
	Page:  "settings",
	Label: "Approvals",
	Props: func(r *web.Request) (any, error) {
		required, err := Required(r)
		return map[string]any{"required": required}, err
	},
}

type settingsForm struct {
	Required bool `json:"required"`
}

// UpdateSettings turns approvals on or off for the console.
func UpdateSettings(r *web.Request) *web.Response {
	form, err := r.Validate[settingsForm]()
	if err != nil {
		return web.Fail(err)
	}
	before, err := Required(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := checkSwitch(r, form.Required); err != nil {
		if refused, ok := errors.AsType[*i18n.Error](err); ok {
			return i18n.InvalidText(r, "required", refused.Text)
		}
		return web.Fail(err)
	}
	value := "0"
	if form.Required {
		value = "1"
	}
	if err := settings.Put(r, KeyRequired, value); err != nil {
		return web.Fail(err)
	}
	oplog.SetChanges(r, map[string]any{KeyRequired: before}, map[string]any{KeyRequired: form.Required})
	i18n.Flash(r, "status", "Settings saved.")
	return web.Redirect(tenancy.Path(r, "/settings"))
}

// checkSwitch refuses turning approvals on where nobody could approve, and off
// while requests wait, which would let whoever asked go ahead alone.
func checkSwitch(ctx context.Context, on bool) error {
	if !on {
		waiting, err := model.Query[Approval]().Where("status", "=", StatusPending).Exists(ctx)
		if err == nil && waiting {
			err = i18n.NewError("Decide or cancel the waiting requests first.")
		}
		return err
	}
	for _, action := range actionsIn(ctx) {
		users, err := actions.UsersWith(ctx, action.Permission)
		if err != nil {
			return err
		}
		active := 0
		for _, user := range users {
			if !user.IsDisabled() {
				active++
			}
		}
		if active < 2 {
			return &i18n.Error{Text: i18n.Key("At least two active people need permission for: :action.").With("action", action.Label)}
		}
	}
	return nil
}
