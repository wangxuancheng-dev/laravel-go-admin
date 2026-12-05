package media

import (
	"context"
	"fmt"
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
	// Href returns the record's console page, or "" when there is none.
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

// NormalizeSource maps free-form upload sources onto the allowed set.
func NormalizeSource(source string) string {
	source = strings.ToLower(strings.TrimSpace(source))
	if _, ok := findUsable(source); ok {
		return source
	}
	return SourceLibrary
}

// SyncUsages replaces every usage row for usableType/usableID with references
// found in body (stable media:{id} refs, or legacy absolute / path URLs).
func SyncUsages(ctx context.Context, usableType string, usableID int64, label, body string) error {
	if _, ok := findUsable(usableType); !ok {
		return fmt.Errorf("media: usable type %q is not registered", usableType)
	}
	ids, err := referencedMediaIDs(ctx, body)
	if err != nil {
		return err
	}
	// One transaction, so a failure can't leave a used file without its usage
	// row (and thus deletable) halfway through the swap.
	return db.Transaction(ctx, func(tx context.Context) error {
		if err := ClearUsages(tx, usableType, usableID); err != nil {
			return err
		}
		for _, id := range ids {
			if err := model.Create(tx, &MediaUsage{
				MediaFileID: id,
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

// ClearUsages drops every usage row for a usable record (e.g. permanent article delete).
func ClearUsages(ctx context.Context, usableType string, usableID int64) error {
	_, err := model.Query[MediaUsage]().
		Where("usable_type", "=", usableType).
		Where("usable_id", "=", usableID).
		Delete(ctx)
	return err
}

// PublicURLsForBody returns browser URLs keyed by media id string for every
// media:{id} reference in body (for editor previews).
func PublicURLsForBody(ctx context.Context, body string) (map[string]string, error) {
	ids := mediaRefIDs(body)
	if len(ids) == 0 {
		return map[string]string{}, nil
	}
	files, err := model.Query[MediaFile]().Scope(softdelete.Alive[MediaFile]).WhereIn("id", ids).Get(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(files))
	for _, file := range files {
		if url := tenancy.PublicURL(ctx, file.Path); url != "" {
			out[strconv.FormatInt(file.ID, 10)] = url
		}
	}
	return out, nil
}

// ResolveBody rewrites media:{id} Markdown URLs to the current public-disk URL
// so API consumers and other readers get a working absolute address without
// storing one in the database.
func ResolveBody(ctx context.Context, body string) string {
	urls, err := PublicURLsForBody(ctx, body)
	if err != nil || len(urls) == 0 {
		return body
	}
	out := body
	for id, publicURL := range urls {
		out = strings.ReplaceAll(out, "(media:"+id+")", "("+publicURL+")")
	}
	return out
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
	var legacy []string
	for _, raw := range urls {
		if id, ok := ParseRef(raw); ok {
			if _, dup := seen[id]; dup {
				continue
			}
			seen[id] = struct{}{}
			ids = append(ids, id)
			continue
		}
		legacy = append(legacy, raw)
	}

	if len(ids) > 0 {
		alive, err := model.Query[MediaFile]().Scope(softdelete.Alive[MediaFile]).WhereIn("id", ids).Get(ctx)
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

	paths := storedPathCandidates(ctx, legacy)
	if len(paths) == 0 {
		return ids, nil
	}

	files, err := model.Query[MediaFile]().Scope(softdelete.Alive[MediaFile]).WhereIn("path", paths).Get(ctx)
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		if _, ok := seen[file.ID]; ok {
			continue
		}
		seen[file.ID] = struct{}{}
		ids = append(ids, file.ID)
	}
	return ids, nil
}

// storedPathCandidates turns pasted media URLs into the stored paths they may
// name, for one indexed lookup. Bodies hold such URLs when an API client sends
// back a body it read (the API resolves media:{id} refs to public URLs), or
// from before refs existed. Every upload, restored ones included, is stored
// directly under tenancy.FilePath(ctx, "media"), so a URL's last segment is
// enough. The host is ignored, so a CDN URL for the same file counts; stored
// names are random, so links to anything else simply match nothing.
func storedPathCandidates(ctx context.Context, urls []string) []string {
	dir := tenancy.FilePath(ctx, "media")
	seen := map[string]struct{}{}
	var paths []string
	for _, raw := range urls {
		parsed, err := url.Parse(raw)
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
