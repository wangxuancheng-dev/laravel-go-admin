package media

import (
	"context"
	"errors"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

// listFolders is every folder by name, with how many live files it holds.
func listFolders(ctx context.Context) ([]MediaFolder, error) {
	return model.Query[MediaFolder]().
		WithCountQuery("files", func(q *model.Builder[MediaFile]) *model.Builder[MediaFile] {
			return q.WhereNull("deleted_at")
		}).
		OrderBy("name").
		Get(ctx)
}

type FolderForm struct {
	Name string `json:"name"`
}

func (f *FolderForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Name, rule.Required, rule.Max(100), rule.Regex(`\S`)))
}

var errFolderTaken = errors.New("media: folder name taken")

const folderTakenMessage = "A folder with this name already exists."

func FolderStore(r *web.Request) *web.Response {
	form, err := r.Validate[FolderForm]()
	if err != nil {
		return web.Fail(err)
	}
	folder := MediaFolder{Name: strings.TrimSpace(form.Name)}
	if err := saveFolder(r, &folder, nil); errors.Is(err, errFolderTaken) {
		return web.Invalid("name", folderTakenMessage)
	} else if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "status", "Folder created.")
	return web.Back()
}

func FolderUpdate(r *web.Request) *web.Response {
	folder, err := model.Query[MediaFolder]().FromRoute(r, "mediaFolder")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[FolderForm]()
	if err != nil {
		return web.Fail(err)
	}
	if err := saveFolder(r, &folder, db.Values{"name": strings.TrimSpace(form.Name)}); errors.Is(err, errFolderTaken) {
		return web.Invalid("name", folderTakenMessage)
	} else if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "status", "Folder renamed.")
	return web.Back()
}

// FolderDestroy deletes a folder; its files stay in the library, in no folder.
func FolderDestroy(r *web.Request) *web.Response {
	folder, err := model.Query[MediaFolder]().FromRoute(r, "mediaFolder")
	if err != nil {
		return web.Fail(err)
	}
	err = db.Transaction(r, func(tx context.Context) error {
		if _, err := model.Query[MediaFile]().Where("folder_id", "=", folder.ID).Update(tx, db.Values{"folder_id": nil}); err != nil {
			return err
		}
		return model.Delete(tx, &folder)
	})
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "status", "Folder deleted. Its files are now in no folder.")
	return web.RedirectRoute("media.index")
}

// FolderIndex lists folders as JSON, for the API and the editor's picker.
func FolderIndex(r *web.Request) *web.Response {
	folders, err := listFolders(r)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"data": folders})
}

// saveFolder creates folder, or with values renames it, keeping names unique.
func saveFolder(ctx context.Context, folder *MediaFolder, values db.Values) error {
	name := folder.Name
	if values != nil {
		name, _ = values["name"].(string)
	}
	taken, err := model.Query[MediaFolder]().Where("name", "=", name).Where("id", "!=", folder.ID).Exists(ctx)
	if err != nil {
		return err
	}
	if taken {
		return errFolderTaken
	}
	if values == nil {
		return model.Create(ctx, folder)
	}
	return model.Update(ctx, folder, values)
}
