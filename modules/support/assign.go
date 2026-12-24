package support

import (
	"context"
	"errors"
	"math/rand/v2"
	"net/http"
	"slices"
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/i18n"
	"app/internal/softdelete"
	"app/internal/tenancy"
	"app/models"
)

// An agent counts as online while the support page is open: it polls every
// few seconds, and each load marks them for onlineFor.
const onlineFor = 30 * time.Second

func onlineKey(userID int64) string { return "support:online:" + strconv.FormatInt(userID, 10) }

func markOnline(ctx context.Context, userID int64) error {
	return tenancy.Cache(ctx).Put(ctx, onlineKey(userID), true, onlineFor)
}

// An agent's status says whether they take new chats: an available agent
// does while their desk is open; a busy one keeps answering theirs only. An
// agent whose desk is closed counts as offline whatever they chose.
const (
	StatusAvailable = "available"
	StatusBusy      = "busy"
	StatusOffline   = "offline"
)

func statusKey(userID int64) string { return "support:status:" + strconv.FormatInt(userID, 10) }

// agentStatus is the status the agent last chose, available until they do.
func agentStatus(ctx context.Context, userID int64) (string, error) {
	status, ok, err := tenancy.Cache(ctx).Get[string](ctx, statusKey(userID))
	if err != nil || !ok {
		return StatusAvailable, err
	}
	return status, nil
}

func setAgentStatus(ctx context.Context, userID int64, status string) error {
	return tenancy.Cache(ctx).Put(ctx, statusKey(userID), status, 90*24*time.Hour)
}

// Agent is an account Settings name to answer chats, with their status and
// how many open chats they hold.
type Agent struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Online bool   `json:"online"`
	Status string `json:"status"`
	Open   int    `json:"open"`
}

// staff is the console's live, enabled accounts, or only those in ids.
func staff(ctx context.Context, ids []int64) ([]models.User, error) {
	q := model.Query[models.User]().Scope(softdelete.Alive[models.User]).WhereNull("disabled_at")
	if ids != nil {
		q = q.WhereIn("id", ids)
	}
	return q.OrderBy("name").Get(ctx)
}

// agents are the accounts Settings name to answer chats: new chats go to
// those online, and chats are handed among them.
func agents(ctx context.Context) ([]Agent, error) {
	s, err := loadSettings(ctx)
	if err != nil || len(s.Agents) == 0 {
		return nil, err
	}
	users, err := staff(ctx, s.Agents)
	if err != nil {
		return nil, err
	}
	held, err := model.Query[Conversation]().Where("status", "=", StatusOpen).WhereNotNull("agent_id").
		Pluck[int64](ctx, "agent_id")
	if err != nil {
		return nil, err
	}
	out := make([]Agent, len(users))
	for i, u := range users {
		online, err := tenancy.Cache(ctx).Has(ctx, onlineKey(u.ID))
		if err != nil {
			return nil, err
		}
		status, err := agentStatus(ctx, u.ID)
		if err != nil {
			return nil, err
		}
		open := 0
		for _, id := range held {
			if id == u.ID {
				open++
			}
		}
		if !online {
			status = StatusOffline
		}
		out[i] = Agent{ID: u.ID, Name: u.Name, Online: online, Status: status, Open: open}
	}
	return out, nil
}

func isAgent(ctx context.Context, userID int64) (bool, error) {
	s, err := loadSettings(ctx)
	return err == nil && slices.Contains(s.Agents, userID), err
}

// canUseDesk reports whether the signed-in user may open the desk: as an
// agent Settings name, or holding the permission to oversee every chat.
func canUseDesk(ctx context.Context) bool {
	user := authz.User(ctx)
	if user == nil {
		return false
	}
	if authz.Can(ctx, replyPermission(ctx)) {
		return true
	}
	agent, _ := isAgent(ctx, user.ID)
	return agent
}

// deskAccess guards the desk with canUseDesk.
type deskAccess struct{}

func (deskAccess) Handle(r *web.Request, next web.Next) *web.Response {
	if !canUseDesk(r) {
		return web.Abort(http.StatusForbidden)
	}
	return next(r)
}

// pickAgent chooses who answers a new chat: an agent online and available
// with room under the console's cap, during business hours. It is nil when
// there is none, and the chat waits for someone to take it.
func pickAgent(ctx context.Context, s Settings) (*int64, error) {
	return pickAgentBut(ctx, s, 0)
}

// pickAgentBut is pickAgent passing over the agent with id except.
func pickAgentBut(ctx context.Context, s Settings, except int64) (*int64, error) {
	if !openNow(ctx, s) {
		return nil, nil
	}
	all, err := agents(ctx)
	if err != nil {
		return nil, err
	}
	var free []Agent
	for _, a := range all {
		if a.ID != except && a.Status == StatusAvailable && (s.Capacity == 0 || a.Open < s.Capacity) {
			free = append(free, a)
		}
	}
	if len(free) == 0 {
		return nil, nil
	}
	if s.Strategy == StrategyLeast {
		fewest := slices.MinFunc(free, func(a, b Agent) int { return a.Open - b.Open }).Open
		free = slices.DeleteFunc(free, func(a Agent) bool { return a.Open > fewest })
	}
	chosen, err := pick(ctx, s.Strategy, "support:next-agent", free)
	return &chosen.ID, err
}

// drain hands the chats waiting for an agent, oldest first, to those free to
// take them: run as agents come back, free up or open for the day.
func drain(ctx context.Context, s Settings) error {
	if s.Mode != ModeOwn {
		return nil
	}
	waiting, err := model.Query[Conversation]().WhereEq("status", StatusOpen).WhereNull("agent_id").
		OrderBy("id").Limit(20).Get(ctx)
	if err != nil {
		return err
	}
	for i := range waiting {
		agentID, err := pickAgent(ctx, s)
		if err != nil || agentID == nil {
			return err
		}
		if err := assign(ctx, &waiting[i], *agentID, 0); err != nil && !errors.Is(err, errTaken) {
			return err
		}
	}
	return reassignUnanswered(ctx, s)
}

// reassignUnanswered hands each chat whose visitor has waited on its agent
// past Settings' limit to another agent free to take it. One with nobody
// else free stays put: the queue would only give it back.
func reassignUnanswered(ctx context.Context, s Settings) error {
	if s.ReassignMinutes == 0 {
		return nil
	}
	cutoff := date.Now(ctx).Add(-time.Duration(s.ReassignMinutes) * time.Minute)
	stale, err := model.Query[Conversation]().WhereEq("status", StatusOpen).WhereNotNull("agent_id").
		WhereLt("awaiting_since", cutoff).WhereLt("assigned_at", cutoff).OrderBy("awaiting_since").Limit(20).Get(ctx)
	if err != nil {
		return err
	}
	for i := range stale {
		c := &stale[i]
		agentID, err := pickAgentBut(ctx, s, *c.AgentID)
		if err != nil || agentID == nil {
			return err
		}
		why := i18n.Key("Nobody had replied for :minutes minutes.", "minutes", strconv.Itoa(s.ReassignMinutes))
		if err := say(ctx, *c, why); err != nil {
			return err
		}
		if err := assign(ctx, c, *agentID, 0); err != nil && !errors.Is(err, errTaken) {
			return err
		}
	}
	return nil
}

// pick takes one of from at random, or each in turn with counter keeping the
// place. from must not be empty.
func pick[T any](ctx context.Context, strategy, counter string, from []T) (T, error) {
	if strategy != StrategySequence {
		return from[rand.IntN(len(from))], nil
	}
	n, err := tenancy.Cache(ctx).IncrementOrAdd(ctx, counter, 1, 365*24*time.Hour)
	if err != nil {
		var zero T
		return zero, err
	}
	return from[int((n-1)%int64(len(from)))], nil
}
