package media

import (
	"context"
	"errors"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/softdelete"
	"app/internal/tenancy"
)

// trashFile moves a live file to trash, unless something still uses it. Its
// copies and share links go, and a public file's object leaves the public
// disk, so old links stop working even if it is restored.
func trashFile(ctx context.Context, file *MediaFile) error {
	if count, err := usageCount(ctx, file.ID); err != nil {
		return err
	} else if count > 0 {
		return errInUse
	}
	if err := dropDerived(ctx, file.ID); err != nil {
		return err
	}
	if !file.Private() {
		if err := quarantine(ctx, file); err != nil {
			return err
		}
	}
	return softdelete.Delete(ctx, file)
}

// dropDerived deletes everything made from a file: its copies (watermarked,
// thumbnail, medium) with their objects, and its share links.
func dropDerived(ctx context.Context, fileID int64) error {
	if err := dropVariants(ctx, fileID); err != nil {
		return err
	}
	_, err := model.Query[MediaShare]().Where("media_file_id", "=", fileID).Delete(ctx)
	return err
}

var errKindChanged = errors.New("media: replacement is a different kind of file")

// replaceFile swaps a live file's contents for data, keeping its id, so every
// media:{id} reference shows the new contents. Its copies are made again; a
// public file's old URL stops working, as the new contents get a new name.
// An image can only be replaced by an image, since records may embed it.
func replaceFile(ctx context.Context, file *MediaFile, data []byte, extension, mime string) error {
	if isImage(file.Mime) != isImage(mime) {
		return errKindChanged
	}
	if !file.Private() {
		data = stripMetadata(data, mime)
	}
	if grow := int64(len(data)) - file.Size; grow > 0 {
		if err := ensureRoom(ctx, grow); err != nil {
			return err
		}
	}
	disk, dir := storageFor(ctx, file.Private())
	key := tenancy.FilePath(ctx, path.Join(dir, uuid.New().String()+"."+extension))
	if err := disk.Put(ctx, key, data); err != nil {
		return err
	}
	if err := dropVariants(ctx, file.ID); err != nil {
		_ = disk.Delete(ctx, key)
		return err
	}
	old := *file
	if err := model.Update(ctx, file, db.Values{
		"path":     key,
		"mime":     mime,
		"size":     int64(len(data)),
		"checksum": checksumOf(data),
	}); err != nil {
		_ = disk.Delete(ctx, key)
		return err
	}
	removeObjects(ctx, old)
	file.Variants = nil
	addSizes(ctx, file, data)
	return nil
}

// restoreFile brings a trashed file back with fresh scaled copies.
func restoreFile(ctx context.Context, file *MediaFile) error {
	if !file.Private() {
		if err := unquarantine(ctx, file); err != nil {
			return err
		}
	}
	if err := softdelete.Restore(ctx, file); err != nil {
		return err
	}
	if data, err := readFile(ctx, *file); err == nil {
		addSizes(ctx, file, data)
	}
	return nil
}

// quarantine moves a public media object onto the private disk so the old
// public URL stops serving it while the row sits in trash.
func quarantine(ctx context.Context, file *MediaFile) error {
	data, err := tenancy.GetPublic(ctx, file.Path)
	if err != nil {
		return err
	}
	trash := tenancy.FilePath(ctx, path.Join("media/trash", strconv.FormatInt(file.ID, 10), filepath.Base(file.Path)))
	if err := tenancy.PrivateDisk(ctx).Put(ctx, trash, data); err != nil {
		return err
	}
	if err := tenancy.DeletePublic(ctx, file.Path); err != nil {
		_ = tenancy.DeletePrivate(ctx, trash)
		return err
	}
	return model.Update(ctx, file, db.Values{"path": trash})
}

func unquarantine(ctx context.Context, file *MediaFile) error {
	data, err := tenancy.GetPrivate(ctx, file.Path)
	if err != nil {
		return err
	}
	ext := strings.TrimPrefix(filepath.Ext(file.Path), ".")
	if ext == "" {
		ext = "bin"
	}
	stored := tenancy.FilePath(ctx, path.Join("media", uuid.New().String()+"."+ext))
	if err := tenancy.PublicDisk(ctx).Put(ctx, stored, data); err != nil {
		return err
	}
	trash := file.Path
	if err := model.Update(ctx, file, db.Values{"path": stored}); err != nil {
		_ = tenancy.DeletePublic(ctx, stored)
		return err
	}
	_ = tenancy.DeletePrivate(ctx, trash)
	return nil
}
