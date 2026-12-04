package tenancy

import (
	"context"

	"go.laravel.com/session"
)

// Sessions scopes the user index of a shared session store to the bound
// tenant or console. Every tenant's sessions live in one table keyed by user
// ID, so without it "sign out other sessions" for user 1 of one tenant would
// also sign out user 1 of every other tenant and the platform. Resolve must
// run before StartSession so the store sees the tenant.
type Sessions struct {
	session.Store
}

func (s Sessions) Write(ctx context.Context, id string, payload []byte, write session.Write) error {
	if write.UserID != "" {
		write.UserID = keyPrefix(ctx) + write.UserID
	}
	return s.Store.Write(ctx, id, payload, write)
}

func (s Sessions) DestroyOthers(ctx context.Context, userID, except string) error {
	users, ok := s.Store.(session.UserSessions)
	if !ok {
		return nil
	}
	return users.DestroyOthers(ctx, keyPrefix(ctx)+userID, except)
}

func (s Sessions) CollectGarbage(ctx context.Context) error {
	if gc, ok := s.Store.(session.GarbageCollector); ok {
		return gc.CollectGarbage(ctx)
	}
	return nil
}
