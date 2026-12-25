package media

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/softdelete"
	"app/internal/tenancy"
)

var (
	markdownURLPattern = regexp.MustCompile(`!\[[^\]]*]\(([^)\s]+)\)|\[[^\]]*]\(([^)\s]+)\)`)
	mediaRefPattern    = regexp.MustCompile(`^media:(\d+)$`)
	// mediaImagePattern is a Markdown image of a library file: its alt text and id.
	mediaImagePattern = regexp.MustCompile(`!\[([^\]]*)]\(media:(\d+)\)`)
	fileRoutePattern  = regexp.MustCompile(`^(?:/api/v1|/admin)/media/(\d+)/(?:file|thumb|medium)$`)
)

// Ref is the stable Markdown URL for a media file (disk-independent).
func Ref(id int64) string {
	return "media:" + strconv.FormatInt(id, 10)
}

// ParseRef extracts a media file id from a media:{id} URL.
func ParseRef(raw string) (int64, bool) {
	match := mediaRefPattern.FindStringSubmatch(strings.TrimSpace(raw))
	if match == nil {
		return 0, false
	}
	id, err := strconv.ParseInt(match[1], 10, 64)
	if err != nil || id < 1 {
		return 0, false
	}
	return id, true
}

// Usable is a kind of record that references media files, such as an article.
// The module that owns the record registers it, so media never imports its
// consumers and a new consumer needs no change here.
type Usable struct {
	// Type is stored as media_usages.usable_type, and as media_files.source
	// for files uploaded from that record's editor.
	Type string
	// Label names the record kind next to a usage ("Article"); SourceLabel
	// names its editor in the source filter ("Article editor"). Both are
	// English UI strings the frontend translates.
	Label       string
	SourceLabel string
	// Href returns the record's page in the tenant console, without the
	// console's prefix. Leave it nil when there is none.
	Href func(id int64) string
}

var usables []Usable

// RegisterUsable is called from the consuming module's init.
func RegisterUsable(u Usable) {
	if u.Type == "" || u.Type == SourceLibrary {
		panic(fmt.Sprintf("media: invalid usable type %q", u.Type))
	}
	if _, ok := findUsable(u.Type); ok {
		panic(fmt.Sprintf("media: usable %q registered twice", u.Type))
	}
	usables = append(usables, u)
}

func findUsable(usableType string) (Usable, bool) {
	i := slices.IndexFunc(usables, func(u Usable) bool { return u.Type == usableType })
	if i < 0 {
		return Usable{}, false
	}
	return usables[i], true
}

func usableTypes() []string {
	types := make([]string, len(usables))
	for i, u := range usables {
		types[i] = u.Type
	}
	return types
}

// sources lists every accepted upload source, blank meaning the library.
func sources() []string {
	return append([]string{"", SourceLibrary}, usableTypes()...)
}

// fileRouteID reads the file id from a link to ShowFile, which is how a
// private file appears in a body an API client read and sent back.
func fileRouteID(raw string) (int64, bool) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return 0, false
	}
	match := fileRoutePattern.FindStringSubmatch(parsed.Path)
	if match == nil {
		return 0, false
	}
	id, err := strconv.ParseInt(match[1], 10, 64)
	return id, err == nil && id > 0
}

// NormalizeSource maps free-form upload sources onto the allowed set.
func NormalizeSource(source string) string {
	source = strings.ToLower(strings.TrimSpace(source))
	if _, ok := findUsable(source); ok {
		return source
	}
	return SourceLibrary
}

// SyncUsages replaces every usage row for usableType/usableID with references
// found in body: media:{id} refs, and pasted URLs of files or their copies.
func SyncUsages(ctx context.Context, usableType string, usableID int64, label, body string) error {
	ids, err := referencedMediaIDs(ctx, body)
	if err != nil {
		return err
	}
	return SyncIDs(ctx, usableType, usableID, label, ids...)
}

// SyncIDs replaces every usage row for usableType/usableID with the given
// alive file ids (for single-file fields such as a workspace logo). An empty
// ids list clears the usages. Unknown or trashed ids are ignored.
func SyncIDs(ctx context.Context, usableType string, usableID int64, label string, ids ...int64) error {
	if _, ok := findUsable(usableType); !ok {
		return fmt.Errorf("media: usable type %q is not registered", usableType)
	}
	alive, err := aliveFiles(ctx, uniqueIDs(ids))
	if err != nil {
		return err
	}
	// One transaction, so a failure can't leave a used file without its usage
	// row (and thus deletable) halfway through the swap.
	return db.Transaction(ctx, func(tx context.Context) error {
		if err := ClearUsages(tx, usableType, usableID); err != nil {
			return err
		}
		for _, file := range alive {
			if err := model.Create(tx, &MediaUsage{
				MediaFileID: file.ID,
				UsableType:  usableType,
				UsableID:    usableID,
				Label:       label,
			}); err != nil {
				return err
			}
		}
		return nil
	})
}

func uniqueIDs(ids []int64) []int64 {
	seen := map[int64]struct{}{}
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id < 1 {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

// ClearUsages drops every usage row for a usable record (e.g. permanent article delete).
func ClearUsages(ctx context.Context, usableType string, usableID int64) error {
	_, err := model.Query[MediaUsage]().
		Where("usable_type", "=", usableType).
		Where("usable_id", "=", usableID).
		Delete(ctx)
	return err
}

// PublicURLsForBody returns browser URLs keyed by media id string for every
// media:{id} reference in body (for editor previews, which show originals).
func PublicURLsForBody(ctx context.Context, body string) (map[string]string, error) {
	refs, err := resolveRefs(ctx, body, false, false)
	out := make(map[string]string, len(refs))
	for _, ref := range refs {
		out[strconv.FormatInt(ref.file.ID, 10)] = ref.link
	}
	return out, err
}

// resolvedRef is a file a body refers to and the link it is shown by.
type resolvedRef struct {
	file    MediaFile
	link    string
	stamped bool
}

func resolveRefs(ctx context.Context, body string, api, watermarked bool) ([]resolvedRef, error) {
	files, err := aliveFiles(ctx, mediaRefIDs(body))
	if err != nil || len(files) == 0 {
		return nil, err
	}
	copies := map[int64]MediaVariant{}
	if watermarked && Protected(ctx) {
		if copies, err = watermarkedCopies(ctx, files); err != nil {
			return nil, err
		}
	}
	out := make([]resolvedRef, 0, len(files))
	for _, file := range files {
		ref := resolvedRef{file: file, link: fileURL(ctx, file, api)}
		if variant, ok := copies[file.ID]; ok {
			ref.link, ref.stamped = tenancy.PublicURL(ctx, variant.Path), true
		}
		if ref.link != "" {
			out = append(out, ref)
		}
	}
	return out, nil
}

// BodyImage is an image a resolved body shows, found by its URL there, so a
// reader can hold its space before it loads and pick a size for the screen.
type BodyImage struct {
	URL    string `json:"url"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	// Srcset offers the screen-sized copy next to the full image; empty when
	// the image has one size, or is watermarked and only its stamped copy may
	// be shown.
	Srcset string `json:"srcset,omitempty"`
}

// ResolveBody rewrites media:{id} Markdown URLs for API readers: public files
// to their current public URL, private ones to the token-authorized API route,
// so nothing location-specific is stored in the database. With watermarked,
// public images point at their stamped copy instead; if a copy can't be made
// the refs stay unresolved rather than exposing the originals. It also lists
// the images whose size is known, and gives images the library's current alt
// text where the body has none of its own (withLibraryAlt).
func ResolveBody(ctx context.Context, body string, watermarked bool) (string, []BodyImage) {
	refs, err := resolveRefs(ctx, body, true, watermarked)
	if err == nil {
		var images []BodyImage
		images, err = bodyImages(ctx, refs)
		if err == nil {
			body = withLibraryAlt(body, refs)
			for _, ref := range refs {
				body = strings.ReplaceAll(body, "("+Ref(ref.file.ID)+")", "("+ref.link+")")
			}
			return body, images
		}
	}
	slog.ErrorContext(ctx, "Resolving media refs failed.", "error", err)
	return body, []BodyImage{}
}

// withLibraryAlt replaces the alt text of a body's library images with the
// file's current alt text when the body's is empty or only the file name the
// editor fills in (with or without its extension), so alt text written in the
// library later reaches articles that already show the image. Alt text the
// author wrote in the body is kept.
func withLibraryAlt(body string, refs []resolvedRef) string {
	files := make(map[string]MediaFile, len(refs))
	for _, ref := range refs {
		if ref.file.Alt != "" {
			files[strconv.FormatInt(ref.file.ID, 10)] = ref.file
		}
	}
	if len(files) == 0 {
		return body
	}
	return mediaImagePattern.ReplaceAllStringFunc(body, func(image string) string {
		match := mediaImagePattern.FindStringSubmatch(image)
		file, ok := files[match[2]]
		alt := strings.TrimSpace(match[1])
		if !ok || (alt != "" && alt != file.Name && alt != strings.TrimSuffix(file.Name, path.Ext(file.Name))) {
			return image
		}
		return "![" + strings.NewReplacer("[", "", "]", "").Replace(file.Alt) + "](media:" + match[2] + ")"
	})
}

func bodyImages(ctx context.Context, refs []resolvedRef) ([]BodyImage, error) {
	var ids []int64
	for _, ref := range refs {
		ids = append(ids, ref.file.ID)
	}
	mediums := map[int64]MediaVariant{}
	if len(ids) > 0 {
		variants, err := model.Query[MediaVariant]().
			WhereIn("media_file_id", ids).
			Where("kind", "=", VariantMedium).
			Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, variant := range variants {
			mediums[variant.MediaFileID] = variant
		}
	}
	images := []BodyImage{}
	for _, ref := range refs {
		file := ref.file
		if file.Width == nil || file.Height == nil {
			continue
		}
		image := BodyImage{URL: ref.link, Width: *file.Width, Height: *file.Height}
		if medium, ok := mediums[file.ID]; ok && !ref.stamped {
			image.Srcset = fmt.Sprintf("%s %dw, %s %dw",
				sizeLink(ctx, file, medium, true), scaledWidth(image.Width, image.Height, mediumBox), ref.link, image.Width)
		}
		images = append(images, image)
	}
	return images, nil
}

// fileURL is where a browser, or with api an API client, fetches the file.
// Private files are only reachable through the app's authorized route.
func fileURL(ctx context.Context, file MediaFile, api bool) string {
	if !file.Private() {
		return tenancy.PublicURL(ctx, file.Path)
	}
	prefix := tenancy.Path(ctx, "/media/")
	if api {
		prefix = "/api/v1/media/"
	}
	return prefix + strconv.FormatInt(file.ID, 10) + "/file"
}

func usageCount(ctx context.Context, mediaFileID int64) (int, error) {
	return model.Query[MediaUsage]().Where("media_file_id", "=", mediaFileID).Count(ctx)
}

func referencedMediaIDs(ctx context.Context, body string) ([]int64, error) {
	urls := extractMarkdownURLs(body)
	if len(urls) == 0 {
		return nil, nil
	}

	var ids []int64
	seen := map[int64]struct{}{}
	var pasted []string
	for _, raw := range urls {
		if id, ok := ParseRef(raw); ok {
			if _, dup := seen[id]; dup {
				continue
			}
			seen[id] = struct{}{}
			ids = append(ids, id)
			continue
		}
		pasted = append(pasted, raw)
	}

	if len(ids) > 0 {
		alive, err := aliveFiles(ctx, ids)
		if err != nil {
			return nil, err
		}
		ids = ids[:0]
		seen = map[int64]struct{}{}
		for _, file := range alive {
			seen[file.ID] = struct{}{}
			ids = append(ids, file.ID)
		}
	}

	found, err := fileIDsForURLs(ctx, pasted)
	if err != nil {
		return nil, err
	}
	for _, id := range found {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	return ids, nil
}

// fileIDsForURLs finds the live files that pasted URLs point at: a file's own
// public URL, the URL of a copy made from it (which leads back to the
// original), or a private file's route. Bodies hold such URLs when an API
// client sends back a body it read.
func fileIDsForURLs(ctx context.Context, urls []string) ([]int64, error) {
	var ids []int64
	var rest []string
	for _, raw := range urls {
		if id, ok := fileRouteID(raw); ok {
			ids = append(ids, id)
			continue
		}
		rest = append(rest, raw)
	}

	if paths := storedPathCandidates(rest, tenancy.FilePath(ctx, "media/variants")); len(paths) > 0 {
		variants, err := model.Query[MediaVariant]().WhereIn("path", paths).Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, variant := range variants {
			ids = append(ids, variant.MediaFileID)
		}
	}
	if len(ids) > 0 {
		files, err := aliveFiles(ctx, ids)
		if err != nil {
			return nil, err
		}
		ids = ids[:0]
		for _, file := range files {
			ids = append(ids, file.ID)
		}
	}

	if paths := storedPathCandidates(rest, tenancy.FilePath(ctx, "media")); len(paths) > 0 {
		files, err := model.Query[MediaFile]().Scope(softdelete.Alive[MediaFile]).WhereIn("path", paths).Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, file := range files {
			ids = append(ids, file.ID)
		}
	}
	return ids, nil
}

// storedPathCandidates turns pasted URLs into the stored paths under dir they
// may name, for one indexed lookup. Uploads (restored ones included) and
// copies are each stored directly under one directory, so a URL's last
// segment is enough. The host is ignored, so a CDN URL for the same file
// counts; stored names are random, so links to anything else match nothing.
func storedPathCandidates(urls []string, dir string) []string {
	seen := map[string]struct{}{}
	var paths []string
	for _, raw := range urls {
		parsed, err := url.Parse(strings.TrimSpace(raw))
		if err != nil {
			continue
		}
		base := path.Base(parsed.Path)
		if base == "." || base == "/" {
			continue
		}
		stored := path.Join(dir, base)
		if _, dup := seen[stored]; dup {
			continue
		}
		seen[stored] = struct{}{}
		paths = append(paths, stored)
	}
	return paths
}

func mediaRefIDs(body string) []int64 {
	var ids []int64
	seen := map[int64]struct{}{}
	for _, raw := range extractMarkdownURLs(body) {
		id, ok := ParseRef(raw)
		if !ok {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	return ids
}

func extractMarkdownURLs(body string) []string {
	matches := markdownURLPattern.FindAllStringSubmatch(body, -1)
	if len(matches) == 0 {
		return nil
	}
	out := make([]string, 0, len(matches))
	for _, match := range matches {
		for _, group := range match[1:] {
			if group != "" {
				out = append(out, strings.TrimSpace(group))
			}
		}
	}
	return out
}
