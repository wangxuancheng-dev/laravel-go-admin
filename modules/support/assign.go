package support

import (
	"context"
	"math/rand/v2"
	"net/http"
	"slices"
	"strconv"
	"time"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/authz"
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
// does while their desk is open; a busy or away one doesn't.
const (
	StatusAvailable = "available"
	StatusBusy      = "busy"
	StatusAway      = "away"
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
	if !openNow(ctx, s) {
		return nil, nil
	}
	all, err := agents(ctx)
	if err != nil {
		return nil, err
	}
	var free []Agent
	for _, a := range all {
		if a.Online && a.Status == StatusAvailable && (s.Capacity == 0 || a.Open < s.Capacity) {
			free = append(free, a)
		}
	}
	if len(free) == 0 {
		return nil, nil
	}
	chosen, err := pick(ctx, s.Strategy, "support:next-agent", free)
	return &chosen.ID, err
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
