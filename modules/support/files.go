package support

import (
	"context"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/internal/tenancy"
)

// imageTypes are the pictures a chat shows; fileTypes add the documents it
// offers for download. Both are detected from the file's bytes, and
// maxFileKB caps each one.
var (
	imageTypes = []string{"jpg", "png", "gif", "webp"}
	fileTypes  = append([]string{"pdf", "doc", "docx", "xls", "xlsx", "ppt", "pptx", "txt", "csv", "zip"}, imageTypes...)
)

const maxFileKB = 10 << 10

// attach stores upload, if any, as m's file on the private disk, under c.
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

// serveFile serves the file of the route's message when it belongs to c,
// reading both from ctx's database and disk: an image to show, anything else
// to download.
func serveFile(r *web.Request, ctx context.Context, c *Conversation) *web.Response {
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
	disk := tenancy.PrivateDisk(ctx)
	if !strings.HasPrefix(*m.AttachmentType, "image/") {
		return web.DiskDownload(disk, *m.AttachmentPath, *m.AttachmentName)
	}
	// Named as sent, so saving the image doesn't use the stored file's random name.
	return web.DiskFile(disk, *m.AttachmentPath).
		WithHeader("Content-Type", *m.AttachmentType).
		WithHeader("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": *m.AttachmentName}))
}

// FileShow serves a chat's file to the console's agents.
func FileShow(r *web.Request) *web.Response {
	c, err := model.Query[Conversation]().FromRoute(r, "conversation")
	if err != nil {
		return web.Fail(err)
	}
	return serveFile(r, r, &c)
}

// VisitorFileShow serves a file of the visitor's own chat.
func VisitorFileShow(r *web.Request) *web.Response {
	c, err := visitorConversation(r)
	if err != nil {
		return web.Fail(err)
	}
	return serveFile(r, r, c)
}

// HelpFileShow serves a file of the tenant user's own chat with the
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
	return serveFile(r, platform, c)
}
