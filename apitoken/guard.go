package apitoken

import (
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

// User is the request guard for personal access tokens and API client keys.
// Accepts Authorization: Bearer <token> or X-API-Key: <ck_…>.
func User(r *web.Request) (*models.User, error) {
	plain := strings.TrimSpace(r.BearerToken())
	if plain == "" {
		plain = strings.TrimSpace(r.Header.Get("X-API-Key"))
	}
	if plain == "" {
		return nil, nil
	}

	if strings.HasPrefix(plain, "ck_") {
		client, user, err := actions.FindAPIClientActor(r, plain, r.IP())
		if errors.Is(err, actions.ErrAPIClientIPDenied) {
			recordDenied(r, client)
			return nil, auth.Deny("This API client key can't be used from your IP address.")
		}
		if err != nil {
			return nil, err
		}
		if client == nil {
			return nil, nil
		}
		*r = *r.WithContext(authz.WithCredential(authz.WithScopes(r.Context(), client.Scopes), "client:"+strconv.FormatInt(client.ID, 10)))
		if user == nil {
			*r = *r.WithContext(authz.WithService(r.Context(), client.Name))
			svc := &models.User{ID: 0, Name: client.Name, Email: "service:" + client.Name}
			return auth.Found(svc, nil)
		}
		return auth.Found(user, nil)
	}

	user, token, err := actions.FindUserByPlainToken(r, plain)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, nil
	}
	*r = *r.WithContext(authz.WithCredential(r.Context(), "token:"+strconv.FormatInt(token.ID, 10)))
	_ = actions.TouchTokenLastUsed(r, token)
	return auth.Found(user, nil)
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
