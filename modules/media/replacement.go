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

// ReplacementForm is new contents for an existing file. Large files come in
// through ChunkStore with replaces set instead.
type ReplacementForm struct {
	File *web.Upload `json:"file"`
}

func (f *ReplacementForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.File, rule.Required, rule.File, rule.Max(maxUploadBytes>>10), rule.Mimes(allowedTypes...)),
	)
}

// ReplacementStore replaces a file's contents, keeping its id and so every
// reference to it.
func ReplacementStore(r *web.Request) *web.Response {
	file, failed := replaceUpload(r)
	if failed != nil {
		return failed
	}
	if r.ExpectsJSON() {
		return web.JSON(present(r, file))
	}
	inertia.Flash(r, "status", "File replaced.")
	return web.Back()
}

func APIReplacementStore(r *web.Request) *web.Response {
	file, failed := replaceUpload(r)
	if failed != nil {
		return failed
	}
	return web.JSON(presentAPI(r, file))
}

func replaceUpload(r *web.Request) (MediaFile, *web.Response) {
	file, err := model.Query[MediaFile]().Scope(softdelete.Alive[MediaFile]).FromRoute(r, "mediaFile")
	if err != nil {
		return file, web.Fail(err)
	}
	form, err := r.Validate[ReplacementForm]()
	if err != nil {
		return file, web.Fail(err)
	}
	data, extension, mime, err := readUpload(form.File)
	if err == nil {
		err = replaceFile(r, &file, data, extension, mime)
	}
	return file, replaceFailed("file", err)
}

// replaceFailed answers a failed replacement on field, or nil when it worked.
func replaceFailed(field string, err error) *web.Response {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, errKindChanged):
		return web.Invalid(field, "An image can only be replaced by an image, and other files by files that aren't images.")
	case errors.Is(err, errDisallowedType):
		return web.Invalid(field, "This file type is not allowed.")
	case errors.Is(err, errTooLarge):
		return web.Invalid(field, "The file is too large.")
	case errors.Is(err, errStorageFull):
		return web.Invalid(field, storageFullMessage)
	}
	return web.Fail(err)
}
