package registrations

import (
	"go.laravel.com/web"

	"app/handlers/invites"
)

func consumeInvite(r *web.Request, code string) (bool, error) {
	return invites.Consume(r, code)
}
