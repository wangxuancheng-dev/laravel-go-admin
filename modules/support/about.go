package support

import (
	"context"

	"go.laravel.com/model"

	"app/internal/useragent"
	"app/modules/members"
	"app/modules/orders"
)

// About is what the desk shows beside a chat about who is in it.
type About struct {
	Device useragent.Device `json:"device"`
	// Member and Orders are set for a signed-in member of the tenant.
	Member *members.Member      `json:"member"`
	Orders []orders.MemberOrder `json:"orders"`
}

// visitorAbout gathers About for c. On the platform a chat's requester is a
// user in its tenant's database, shown through c.Tenant instead.
func visitorAbout(ctx context.Context, c Conversation) (*About, error) {
	a := &About{}
	if c.VisitorAgent != nil {
		a.Device = useragent.Parse(*c.VisitorAgent)
	}
	if onPlatform(ctx) || c.RequesterID == nil {
		return a, nil
	}
	found, err := model.Query[members.Member]().WhereEq("id", *c.RequesterID).Limit(1).Get(ctx)
	if err != nil || len(found) == 0 {
		return a, err
	}
	a.Member = &found[0]
	a.Orders, err = orders.ForMember(ctx, a.Member.ID, 5)
	return a, err
}
