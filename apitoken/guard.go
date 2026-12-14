package apitoken

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/web"

	"app/actions"
	"app/authz"
	"app/internal/tenancy"
	"app/models"
	"app/seclog"
)

// Resolve finds the request's personal access token or API client key and
// passes on a request whose context carries the credential, its scopes and the
// user it acts as; User reads that user back for auth.Via. It runs as
// middleware because a guard can only return a user: changing the request in
// place (*r = …) races with goroutines already watching its context, such as
// the SQLite driver's interrupt watcher from the lookup query.
type Resolve struct{}

func (Resolve) Handle(r *web.Request, next web.Next) *web.Response {
	ctx, user, err := resolve(r)
	if err != nil {
		return web.Fail(err)
	}
	if user == nil {
		return next(r)
	}
	return next(r.WithContext(context.WithValue(ctx, resolvedUser{}, user)))
}

type resolvedUser struct{}

// User is the request guard for personal access tokens and API client keys
// (Authorization: Bearer <token> or X-API-Key: <ck_…>), as found by Resolve.
func User(r *web.Request) (*models.User, error) {
	user, _ := r.Context().Value(resolvedUser{}).(*models.User)
	return user, nil
}

func resolve(r *web.Request) (context.Context, *models.User, error) {
	ctx := r.Context()
	plain := strings.TrimSpace(r.BearerToken())
	if plain == "" {
		plain = strings.TrimSpace(r.Header.Get("X-API-Key"))
	}
	if plain == "" {
		return ctx, nil, nil
	}

	if strings.HasPrefix(plain, "ck_") {
		client, user, err := actions.FindAPIClientActor(r, plain, r.IP())
		if errors.Is(err, actions.ErrAPIClientIPDenied) {
			recordDenied(r, client)
			return ctx, nil, auth.Deny("This API client key can't be used from your IP address.")
		}
		if err != nil || client == nil {
			return ctx, nil, err
		}
		ctx = authz.WithCredential(authz.WithScopes(ctx, client.Scopes), "client:"+strconv.FormatInt(client.ID, 10))
		if user == nil {
			ctx = authz.WithService(ctx, client.Name)
			user = &models.User{ID: 0, Name: client.Name, Email: "service:" + client.Name}
		}
		return ctx, user, nil
	}

	user, token, err := actions.FindUserByPlainToken(r, plain)
	if err != nil || user == nil {
		return ctx, nil, err
	}
	_ = actions.TouchTokenLastUsed(r, token)
	return authz.WithCredential(ctx, "token:"+strconv.FormatInt(token.ID, 10)), user, nil
}

// recordDenied writes a refused client key to the security log, at most once a
// minute per client and address, so a misconfigured caller retrying in a loop
// doesn't flood it.
func recordDenied(r *web.Request, client *models.APIClient) {
	ip := r.IP()
	key := "api-client-denied:" + strconv.FormatInt(client.ID, 10) + ":" + ip
	if first, err := tenancy.Cache(r).Add(r, key, true, time.Minute); err != nil || !first {
		return
	}
	seclog.FromRequest(r, models.SecAPIClientIPDenied, client.UserID, "", map[string]any{
		"client_id":   client.ID,
		"client_name": client.Name,
		"method":      r.Method,
		"path":        r.URL.Path,
	})
}
