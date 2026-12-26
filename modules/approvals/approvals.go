package approvals

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"app/actions"
	"app/authz"
	"app/internal/i18n"
	"app/internal/module"
	"app/internal/tenancy"
	"app/models"
	"app/modules/settings"
	"app/notifications"
)

const (
	StatusPending = "pending"
	// StatusRunning is an approved action under way. One left there was cut
	// short, so what it did has to be checked by hand.
	StatusRunning   = "running"
	StatusApproved  = "approved"
	StatusRejected  = "rejected"
	StatusCancelled = "cancelled"
	StatusFailed    = "failed"
)

// KeyRequired is the setting that turns approvals on in a console.
const KeyRequired = "approvals_required"

// Action is something a console can require a second person for.
type Action struct {
	Name  string
	Label i18n.Text
	Scope module.Scope
	// Permission is what both asking and approving take.
	Permission string
	// Run does the approved action from the request's payload.
	Run func(ctx context.Context, req Approval) error
}

var registered []Action

// RegisterAction adds an action; call it from the owning package's init.
func RegisterAction(a Action) {
	registered = append(registered, a)
}

func actionsIn(ctx context.Context) []Action {
	scope := tenancy.ScopeOf(ctx)
	return slices.DeleteFunc(slices.Clone(registered), func(a Action) bool { return a.Scope != scope })
}

// allowed lists the console's actions the signed-in user may approve.
func allowed(ctx context.Context) []Action {
	return slices.DeleteFunc(actionsIn(ctx), func(a Action) bool { return !authz.Can(ctx, a.Permission) })
}

// Approval is one action waiting for, or decided by, a second person.
type Approval struct {
	ID     int64  `json:"id"`
	Action string `json:"action"`
	// Subject is what the action is about, such as "payment:5": one request
	// at a time waits for each. Empty has no such limit.
	Subject     string     `json:"-"`
	Summary     i18n.Text  `json:"-"`
	Reason      string     `json:"reason"`
	Href        string     `json:"href"`
	Payload     string     `json:"-"`
	Status      string     `json:"status"`
	RequesterID int64      `json:"requester_id"`
	Requester   string     `json:"requester"`
	DeciderID   *int64     `json:"decider_id"`
	Decider     string     `json:"decider" db:",default"`
	Error       i18n.Text  `json:"-"`
	DecidedAt   *time.Time `json:"decided_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

func (Approval) TableName() string { return "approvals" }

// Decode reads the payload Hold stored into to.
func (a Approval) Decode(to any) error { return json.Unmarshal([]byte(a.Payload), to) }

// Required reports whether ctx's console asks for a second person.
func Required(ctx context.Context) (bool, error) {
	value, err := settings.Get(ctx, KeyRequired, "0")
	return value == "1", err
}

// Hold keeps req (Action, Subject, Summary, Reason and Href) for a second
// person when the console requires one, with payload for the action's Run.
// It reports false when the caller should act now.
func Hold(r *web.Request, req Approval, payload any) (bool, error) {
	required, err := Required(r)
	if err != nil || !required {
		return false, err
	}
	i := slices.IndexFunc(actionsIn(r), func(a Action) bool { return a.Name == req.Action })
	if i < 0 {
		return false, fmt.Errorf("approvals: %q is not an action of this console", req.Action)
	}
	user := authz.User(r)
	if user == nil {
		return false, errors.New("approvals: nobody is signed in")
	}
	if req.Subject != "" {
		waiting, err := model.Query[Approval]().Where("subject", "=", req.Subject).Where("status", "=", StatusPending).Exists(r)
		if err != nil {
			return false, err
		}
		if waiting {
			return false, i18n.NewError("This is already waiting for approval.")
		}
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return false, err
	}
	req.Payload, req.Status = string(raw), StatusPending
	req.RequesterID, req.Requester = user.ID, person(user)
	if err := model.Create(r, &req); err != nil {
		return false, err
	}
	// The request is saved: a notice that fails must not look like it wasn't.
	if err := actions.NotifyOthersWith(r, user.ID, actionsIn(r)[i].Permission, notifications.Notice{
		Type:  NotifyRequested,
		Title: i18n.Key("Approval needed: :action").With("action", req.Summary),
		Body:  i18n.Key("Requested by :name.", "name", req.Requester),
		Href:  tenancy.Path(r, "/approvals"),
	}); err != nil {
		laravel.Report(r, err)
	}
	return true, nil
}

func person(user *models.User) string {
	if email := strings.TrimSpace(user.Email); email != "" {
		return email
	}
	return strings.TrimSpace(user.Name)
}

var errHandled = "This request has already been handled."

// claim moves req from pending to status, naming user as the decider.
func claim(ctx context.Context, req *Approval, status string, user *models.User) error {
	now := date.Now(ctx)
	n, err := db.Table("approvals").WhereEq("id", req.ID).WhereEq("status", StatusPending).
		Update(ctx, db.Values{
			"status": status, "decider_id": user.ID, "decider": person(user),
			"decided_at": now, "updated_at": now,
		})
	if err != nil {
		return err
	}
	if n == 0 {
		return i18n.NewError(errHandled)
	}
	req.Status, req.DeciderID, req.Decider, req.DecidedAt = status, &user.ID, person(user), &now
	return nil
}

// approve runs req's action once. The action's own error is kept on the
// request and returned.
func approve(ctx context.Context, action Action, req Approval, user *models.User) error {
	// A closed browser tab must not stop the action halfway.
	ctx = context.WithoutCancel(ctx)
	if err := claim(ctx, &req, StatusRunning, user); err != nil {
		return err
	}
	runErr := action.Run(ctx, req)
	values := db.Values{"status": StatusApproved}
	if runErr != nil {
		values = db.Values{"status": StatusFailed, "error": i18n.TextOf(runErr)}
	}
	err := model.Update(ctx, &req, values)
	notifyDecided(ctx, req, runErr == nil)
	return errors.Join(runErr, err)
}

func reject(ctx context.Context, req Approval, user *models.User) error {
	if err := claim(ctx, &req, StatusRejected, user); err != nil {
		return err
	}
	notifyDecided(ctx, req, false)
	return nil
}

func notifyDecided(ctx context.Context, req Approval, done bool) {
	title := i18n.Key("Approved: :action")
	if !done {
		title = i18n.Key("Not carried out: :action")
	}
	if err := actions.NotifyUser(ctx, req.RequesterID, notifications.Notice{
		Type:  NotifyDecided,
		Title: title.With("action", req.Summary),
		Body:  i18n.Key("Decided by :name.", "name", req.Decider),
		Href:  tenancy.Path(ctx, "/approvals"),
	}); err != nil {
		laravel.Report(ctx, err)
	}
}

func createApprovalsTable(ctx context.Context) error {
	return schema.Create(ctx, "approvals", func(table *schema.Blueprint) {
		table.ID()
		table.String("action")
		table.String("subject")
		table.Text("summary")
		table.String("reason").Length(500)
		table.String("href")
		table.Text("payload")
		table.String("status")
		table.BigInteger("requester_id")
		table.String("requester")
		table.BigInteger("decider_id").Nullable()
		table.String("decider").Default("")
		table.Text("error").Nullable()
		table.Timestamp("decided_at").Nullable()
		table.Timestamps()

		table.Index("subject", "status")
		table.Index("status", "id")
	})
}
