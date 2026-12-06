package media

import (
	"errors"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/softdelete"
)

type BulkIDs struct {
	IDs []int64 `json:"ids"`
}

func (f *BulkIDs) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.IDs, rule.Required, rule.Min(1), rule.Max(100)))
}

// BulkUpdateForm moves the selected files to a folder (null for none) or
// changes their visibility; fields left out are kept.
type BulkUpdateForm struct {
	IDs        []int64                      `json:"ids"`
	FolderID   validation.Sometimes[*int64] `json:"folder_id"`
	Visibility validation.Sometimes[string] `json:"visibility"`
}

func (f *BulkUpdateForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.IDs, rule.Required, rule.Min(1), rule.Max(100)),
		rule.Field(&f.FolderID, model.Exists[MediaFolder]()),
		rule.Field(&f.Visibility, rule.Required, rule.In(VisibilityPublic, VisibilityPrivate), rule.Func(privateNeedsPlan)),
	)
}

func BulkUpdate(r *web.Request) *web.Response {
	form, err := r.Validate[BulkUpdateForm]()
	if err != nil {
		return web.Fail(err)
	}
	files, err := model.Query[MediaFile]().Scope(softdelete.Alive[MediaFile]).WhereIn("id", form.IDs).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	skipped := 0
	for i := range files {
		err := updateFile(r, &files[i], UpdateForm{FolderID: form.FolderID, Visibility: form.Visibility})
		if errors.Is(err, errInUse) {
			skipped++
			continue
		}
		if err != nil {
			return web.Fail(err)
		}
	}
	return bulkDone(r, "Files updated.", skipped, "Files in use stay public and were skipped.")
}

// BulkDestroy moves the selected files to trash, skipping those in use.
func BulkDestroy(r *web.Request) *web.Response {
	form, err := r.Validate[BulkIDs]()
	if err != nil {
		return web.Fail(err)
	}
	files, err := model.Query[MediaFile]().Scope(softdelete.Alive[MediaFile]).WhereIn("id", form.IDs).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	skipped := 0
	for i := range files {
		err := trashFile(r, &files[i])
		if errors.Is(err, errInUse) {
			skipped++
			continue
		}
		if err != nil {
			return web.Fail(err)
		}
	}
	return bulkDone(r, "Files moved to trash.", skipped, "Files still in use were skipped.")
}

func BulkRestore(r *web.Request) *web.Response {
	form, err := r.Validate[BulkIDs]()
	if err != nil {
		return web.Fail(err)
	}
	files, err := model.Query[MediaFile]().Scope(softdelete.OnlyTrashed[MediaFile]).WhereIn("id", form.IDs).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	for i := range files {
		if err := restoreFile(r, &files[i]); err != nil {
			return web.Fail(err)
		}
	}
	return bulkDone(r, "Files restored.", 0, "")
}

// BulkForceDestroy permanently deletes the selected trashed files.
func BulkForceDestroy(r *web.Request) *web.Response {
	form, err := r.Validate[BulkIDs]()
	if err != nil {
		return web.Fail(err)
	}
	files, err := model.Query[MediaFile]().Scope(softdelete.OnlyTrashed[MediaFile]).WhereIn("id", form.IDs).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	skipped := 0
	for _, file := range files {
		purged, err := purge(r, file)
		if err != nil {
			return web.Fail(err)
		}
		if !purged {
			skipped++
		}
	}
	return bulkDone(r, "Files permanently deleted.", skipped, "Files still in use were skipped.")
}

func bulkDone(r *web.Request, done string, skipped int, skippedMessage string) *web.Response {
	if skipped > 0 {
		inertia.Flash(r, "error", skippedMessage)
	} else {
		inertia.Flash(r, "status", done)
	}
	return web.Back()
}
