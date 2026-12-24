package routes

import (
	"strconv"

	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/internal/module"
	"app/internal/tenancy"
	"app/models"
)

// Channels authorizes private / presence subscriptions. CSV export/import
// progress uses users.{id}.csv-jobs (and platform / tenants variants).
func Channels(channel *routing.Channels) {
	channel.Private("users.{user}.csv-jobs", csvJobsUser)
	channel.Private("platform.users.{user}.csv-jobs", csvJobsPlatform)
	channel.Private("tenants.{tenant}.users.{user}.csv-jobs", csvJobsTenant)
	module.MountChannels(channel)
}

func csvJobsUser(r *web.Request, user *models.User) (bool, error) {
	if tenancy.ScopeOf(r) == module.Platform {
		return false, nil
	}
	if tenancy.Enabled(r) && tenancy.From(r).Tenant == nil {
		return false, nil
	}
	return r.PathValue("user") == strconv.FormatInt(user.ID, 10), nil
}

func csvJobsPlatform(r *web.Request, user *models.User) (bool, error) {
	if tenancy.ScopeOf(r) != module.Platform {
		return false, nil
	}
	return r.PathValue("user") == strconv.FormatInt(user.ID, 10), nil
}

func csvJobsTenant(r *web.Request, user *models.User) (bool, error) {
	state := tenancy.From(r)
	if state.Scope != module.Tenant || state.Tenant == nil {
		return false, nil
	}
	if r.PathValue("tenant") != strconv.FormatInt(state.Tenant.ID, 10) {
		return false, nil
	}
	return r.PathValue("user") == strconv.FormatInt(user.ID, 10), nil
}
