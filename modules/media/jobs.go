package media

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/internal/softdelete"
	"app/internal/tenancy"
)

// MakeSizes draws a file's scaled copies in the background, so uploading a
// large photo doesn't wait for them; lists show the file itself until then.
type MakeSizes struct {
	tenancy.Job
	FileID   int64  `json:"file_id"`
	Checksum string `json:"checksum,omitempty"`
}

func (MakeSizes) JobName() string { return "media.make-sizes" }

func (MakeSizes) JobOptions() queue.Options {
	return queue.Options{Tries: 3, Backoff: []time.Duration{10 * time.Second, time.Minute}, Timeout: 2 * time.Minute, UniqueFor: 15 * time.Minute}
}

func (j MakeSizes) UniqueID() string {
	return tenancy.UniqueKey(j.Tenant, strconv.FormatInt(j.FileID, 10), j.Checksum)
}

// Handle skips a file that is gone or trashed by now, and copies that exist
// already: storeVariant keeps one per size.
func (j MakeSizes) Handle(ctx context.Context) error {
	file, err := model.Query[MediaFile]().Scope(softdelete.Alive[MediaFile]).Where("id", "=", j.FileID).First(ctx)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	data, err := readFile(ctx, file)
	if err != nil {
		return err
	}
	_, err = makeSizes(ctx, file, data)
	return err
}

// queueSizes asks for file's scaled copies. Failing to queue only costs the
// copies, so it is logged rather than failing the upload.
func queueSizes(ctx context.Context, file MediaFile) {
	if !isImage(file.Mime) {
		return
	}
	if _, err := tenancy.Dispatch(ctx, MakeSizes{FileID: file.ID, Checksum: file.Checksum}); err != nil {
		slog.WarnContext(ctx, "Queueing scaled media copies failed.", "media_file_id", file.ID, "error", err)
	}
}
