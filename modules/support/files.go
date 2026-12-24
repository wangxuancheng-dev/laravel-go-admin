package support

import (
	"context"
	"net/http"
	"strconv"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/internal/tenancy"
)

// imageTypes are the pictures a chat message may carry, detected from their
// bytes; maxImageKB caps each one.
var imageTypes = []string{"jpg", "png", "gif", "webp"}

const maxImageKB = 5 << 10

// attach stores upload, if any, as m's image on the private disk, under c.
// shortcut: camera metadata (EXIF location) is kept; strip it as media does
// if chat images are ever shown to anyone but the chat's two sides.
func attach(ctx context.Context, c Conversation, m *Message, upload *web.Upload) error {
	if upload == nil {
		return nil
	}
	stored, err := upload.Store(ctx, tenancy.PrivateDisk(ctx), tenancy.FilePath(ctx, "support/"+strconv.FormatInt(c.ID, 10)))
	if err != nil {
		return err
	}
	name, mime := upload.Name, upload.ContentType()
	m.AttachmentPath, m.AttachmentName, m.AttachmentType = &stored, &name, &mime
	return nil
}

// serveImage serves the image of the route's message when it belongs to c,
// reading both from ctx's database and disk.
func serveImage(r *web.Request, ctx context.Context, c *Conversation) *web.Response {
	id, err := r.PathInt("message")
	if err != nil || c == nil {
		return web.Abort(http.StatusNotFound)
	}
	m, err := model.Query[Message]().Where("conversation_id", "=", c.ID).Find(ctx, id)
	if err != nil {
		return web.Fail(err)
	}
	if m.AttachmentPath == nil {
		return web.Abort(http.StatusNotFound)
	}
	return web.DiskFile(tenancy.PrivateDisk(ctx), *m.AttachmentPath).WithHeader("Content-Type", *m.AttachmentType)
}

// FileShow serves a chat's image to the console's agents.
func FileShow(r *web.Request) *web.Response {
	c, err := model.Query[Conversation]().FromRoute(r, "conversation")
	if err != nil {
		return web.Fail(err)
	}
	return serveImage(r, r, &c)
}

// VisitorFileShow serves an image of the visitor's own chat.
func VisitorFileShow(r *web.Request) *web.Response {
	c, err := visitorConversation(r)
	if err != nil {
		return web.Fail(err)
	}
	return serveImage(r, r, c)
}

// HelpFileShow serves an image of the tenant user's own chat with the
// platform, from the platform's disk.
func HelpFileShow(r *web.Request) *web.Response {
	who, stop := requesterOf(r)
	if stop != nil {
		return stop
	}
	platform := tenancy.AsPlatform(r)
	c, err := latestHelp(platform, who, false)
	if err != nil {
		return web.Fail(err)
	}
	return serveImage(r, platform, c)
}
