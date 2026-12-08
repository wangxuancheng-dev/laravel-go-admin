package routes

import (
	"app/models"

	"go.laravel.com/routing"
	"go.laravel.com/web"
)

// Channels authorizes private / presence subscriptions. The broadcast:demo
// sample uses the public channel "demo" and needs no entry here. With tenancy
// on, put the tenant id in private channel names and check tenancy.From(r).
func Channels(channel *routing.Channels) {
	channel.Private("example-channel", func(_ *web.Request, _ *models.User) (bool, error) {
		return true, nil
	})
}
