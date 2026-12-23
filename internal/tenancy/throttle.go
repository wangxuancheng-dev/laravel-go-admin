package tenancy

import (
	"go.laravel.com/auth"
	"go.laravel.com/middleware"
	"go.laravel.com/web"
)

// Throttle is middleware.Throttle with the client key scoped to the bound
// tenant or console. The framework keys signed-in users by bare user ID, so
// user 1 of one tenant would use up the limit of user 1 in every other tenant
// and the platform.
type Throttle struct {
	middleware.Throttle
}

// ThrottlePerMinute returns a Throttle allowing max requests per minute, in
// the named bucket.
func ThrottlePerMinute(max int, bucket string) Throttle {
	return Throttle{middleware.ThrottlePerMinute(max).WithBucket(bucket)}
}

func (t Throttle) Handle(r *web.Request, next web.Next) *web.Response {
	m := t.Throttle
	if !m.Global {
		who := m.By
		switch {
		case who != "":
		case auth.ID(r) != "":
			who = "user:" + auth.ID(r)
		default:
			who = "ip:" + r.IPNetwork()
		}
		m.By = Key(r, who)
	}
	return m.Handle(r, next)
}
