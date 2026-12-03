package apitoken

import (
	"go.laravel.com/auth"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// User is the request guard for Authorization: Bearer personal access tokens.
func User(r *web.Request) (*models.User, error) {
	user, token, err := actions.FindUserByPlainToken(r, r.BearerToken())
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, nil
	}
	_ = actions.TouchTokenLastUsed(r, token)
	return auth.Found(user, nil)
}
