package support

import (
	"net/http"
	"time"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/i18n"
	"app/models"
	"app/modules/members"
)

// Block keeps a visitor from starting chats or writing in them: whoever
// writes from VisitorIP, and the signed-in member RequesterID.
// shortcut: an address block catches everyone behind the same address
// (an office, a mobile carrier) and misses a visitor who changes it; add
// expiring blocks or a device cookie if that bites.
type Block struct {
	ID          int64        `json:"id"`
	VisitorName string       `json:"visitor_name"`
	VisitorIP   *string      `json:"visitor_ip"`
	RequesterID *int64       `json:"-"`
	UserID      *int64       `json:"user_id"`
	CreatedAt   time.Time    `json:"created_at"`
	UpdatedAt   time.Time    `json:"updated_at"`
	User        *models.User `json:"user,omitzero" model:"belongs_to"`
}

func (Block) TableName() string { return "support_blocks" }

// BlockStore blocks the visitor of the route's chat and ends it. A tenant
// user's Help chat is not a visitor's, so it can't be blocked.
func BlockStore(r *web.Request) *web.Response {
	c, err := model.Query[Conversation]().FromRoute(r, "conversation")
	if err != nil {
		return web.Fail(err)
	}
	if c.TenantID != nil {
		return web.Abort(http.StatusNotFound)
	}
	me := authz.User(r)
	block := Block{VisitorName: c.VisitorName, VisitorIP: c.VisitorIP, RequesterID: c.RequesterID, UserID: &me.ID}
	if err := model.Create(r, &block); err != nil {
		return web.Fail(err)
	}
	if c.Status == StatusOpen {
		if err := closeConversation(r, &c, i18n.Key(":name blocked the visitor.", "name", me.Name)); err != nil {
			return web.Fail(err)
		}
	}
	i18n.Flash(r, "status", "Visitor blocked.")
	return backTo(r, c)
}

// BlockDestroy lets a blocked visitor chat again.
func BlockDestroy(r *web.Request) *web.Response {
	block, err := model.Query[Block]().FromRoute(r, "block")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &block); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "Visitor unblocked.")
	return web.Back()
}

// refuseBlocked is the response turning away a blocked visitor, or nil.
func refuseBlocked(r *web.Request) *web.Response {
	q := model.Query[Block]().WhereEq("visitor_ip", r.IP())
	if m := members.Current(r); m != nil {
		q = q.OrWhereEq("requester_id", m.ID)
	}
	blocked, err := q.Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if blocked {
		return i18n.Invalid(r, "body", "You can't send messages here.")
	}
	return nil
}

// recentBlocks are the blocks Settings list for lifting.
// shortcut: only the latest 200 are listed; page them if a console blocks more.
func recentBlocks(r *web.Request) ([]Block, error) {
	return model.Query[Block]().With("user").OrderByDesc("id").Limit(200).Get(r)
}
