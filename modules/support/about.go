package support

import (
	"context"
	"strings"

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
	// EmailOfMember warns that a visitor who isn't signed in typed a member's
	// email, which proves nothing about who they are.
	EmailOfMember bool `json:"email_of_member"`
}

// visitorAbout gathers About for c. On the platform a chat's requester is a
// user in its tenant's database, shown through c.Tenant instead.
func visitorAbout(ctx context.Context, c Conversation) (*About, error) {
	a := &About{}
	if c.VisitorAgent != nil {
		a.Device = useragent.Parse(*c.VisitorAgent)
	}
	if onPlatform(ctx) {
		return a, nil
	}
	if c.RequesterID == nil {
		if c.VisitorEmail == "" {
			return a, nil
		}
		var err error
		a.EmailOfMember, err = model.Query[members.Member]().WhereEq("email", strings.ToLower(c.VisitorEmail)).Exists(ctx)
		return a, err
	}
	found, err := model.Query[members.Member]().WhereEq("id", *c.RequesterID).Limit(1).Get(ctx)
	if err != nil || len(found) == 0 {
		return a, err
	}
	a.Member = &found[0]
	a.Orders, err = orders.ForMember(ctx, a.Member.ID, 5)
	return a, err
}
