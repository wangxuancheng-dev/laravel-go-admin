package apitoken

import (
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/web"

	"app/actions"
	"app/authz"
	"app/models"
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
		client, user, err := actions.FindAPIClientActor(r, plain)
		if err != nil {
			return nil, err
		}
		if client == nil {
			return nil, nil
		}
		*r = *r.WithContext(authz.WithScopes(r.Context(), client.Scopes))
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
	_ = actions.TouchTokenLastUsed(r, token)
	return auth.Found(user, nil)
}
