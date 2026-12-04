package media

import (
	"context"
	"path/filepath"
	"regexp"
	"strings"

	"go.laravel.com/model"

	"app/internal/softdelete"
	"app/internal/tenancy"
)

var markdownURLPattern = regexp.MustCompile(`!\[[^\]]*]\(([^)\s]+)\)|\[[^\]]*]\(([^)\s]+)\)`)

// NormalizeSource maps free-form upload sources onto the allowed set.
func NormalizeSource(source string) string {
	switch strings.ToLower(strings.TrimSpace(source)) {
	case SourceArticle:
		return SourceArticle
	default:
		return SourceLibrary
	}
}

// SyncUsages replaces every usage row for usableType/usableID with references
// found in body (Markdown image/link URLs pointing at media library files).
func SyncUsages(ctx context.Context, usableType string, usableID int64, label, body string) error {
	if err := ClearUsages(ctx, usableType, usableID); err != nil {
		return err
	}
	ids, err := referencedMediaIDs(ctx, body)
	if err != nil || len(ids) == 0 {
		return err
	}
	seen := map[int64]struct{}{}
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		if err := model.Create(ctx, &MediaUsage{
			MediaFileID: id,
			UsableType:  usableType,
			UsableID:    usableID,
			Label:       label,
		}); err != nil {
			return err
		}
	}
	return nil
}

// ClearUsages drops every usage row for a usable record (e.g. permanent article delete).
func ClearUsages(ctx context.Context, usableType string, usableID int64) error {
	_, err := model.Query[MediaUsage]().
		Where("usable_type", "=", usableType).
		Where("usable_id", "=", usableID).
		Delete(ctx)
	return err
}

func usageCount(ctx context.Context, mediaFileID int64) (int, error) {
	return model.Query[MediaUsage]().Where("media_file_id", "=", mediaFileID).Count(ctx)
}

func referencedMediaIDs(ctx context.Context, body string) ([]int64, error) {
	urls := extractMarkdownURLs(body)
	if len(urls) == 0 {
		return nil, nil
	}
	files, err := model.Query[MediaFile]().Scope(softdelete.Alive[MediaFile]).Get(ctx)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for _, file := range files {
		pub := tenancy.PublicURL(ctx, file.Path)
		base := filepath.Base(file.Path)
		for _, raw := range urls {
			if referencesMedia(raw, pub, file.Path, base) {
				ids = append(ids, file.ID)
				break
			}
		}
	}
	return ids, nil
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

func referencesMedia(raw, publicURL, storedPath, base string) bool {
	if raw == "" {
		return false
	}
	if publicURL != "" && (raw == publicURL || strings.Contains(raw, publicURL)) {
		return true
	}
	if storedPath != "" && strings.Contains(raw, storedPath) {
		return true
	}
	return base != "" && strings.Contains(raw, "/"+base)
}
