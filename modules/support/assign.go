package support

import (
	"context"
	"math/rand/v2"
	"strconv"
	"time"

	"app/actions"
	"app/internal/tenancy"
)

// An agent counts as online while the support page is open: it polls every
// few seconds, and each load marks them for onlineFor.
const onlineFor = 30 * time.Second

func onlineKey(userID int64) string { return "support:online:" + strconv.FormatInt(userID, 10) }

func markOnline(ctx context.Context, userID int64) error {
	return tenancy.Cache(ctx).Put(ctx, onlineKey(userID), true, onlineFor)
}

// Agent is someone who may answer chats.
type Agent struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Online bool   `json:"online"`
}

func agents(ctx context.Context) ([]Agent, error) {
	users, err := actions.UsersWith(ctx, replyPermission(ctx))
	if err != nil {
		return nil, err
	}
	out := make([]Agent, len(users))
	for i, u := range users {
		online, err := tenancy.Cache(ctx).Has(ctx, onlineKey(u.ID))
		if err != nil {
			return nil, err
		}
		out[i] = Agent{ID: u.ID, Name: u.Name, Online: online}
	}
	return out, nil
}

// pickAgent chooses who answers a new chat among the online agents, or nil
// when none is online and the chat waits for someone to take it.
func pickAgent(ctx context.Context, strategy string) (*int64, error) {
	all, err := agents(ctx)
	if err != nil {
		return nil, err
	}
	var online []Agent
	for _, a := range all {
		if a.Online {
			online = append(online, a)
		}
	}
	if len(online) == 0 {
		return nil, nil
	}
	chosen, err := pick(ctx, strategy, "support:next-agent", online)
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
