package jobs

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/storage"
	"go.laravel.com/str"

	"app/actions"
	"app/internal/csvsafe"
	"app/internal/tenancy"
	"app/models"
)

// ImportUsers creates users from a CSV with header name,email,password.
type ImportUsers struct {
	tenancy.ConsoleJob
	ImportID int64 `json:"import_id"`
}

func (ImportUsers) JobOptions() queue.Options {
	return queue.Options{Timeout: 10 * time.Minute, Tries: 2}
}

func (j ImportUsers) Failed(ctx context.Context, err error) error {
	return tenancy.BindConsole(ctx, func(ctx context.Context) error {
		job, findErr := model.Query[models.ImportJob]().Find(ctx, j.ImportID)
		if findErr != nil {
			return nil
		}
		_ = failImport(ctx, &job, err)
		return nil
	})
}

func (j ImportUsers) Handle(ctx context.Context) error {
	job, err := model.Query[models.ImportJob]().Find(ctx, j.ImportID)
	if err != nil {
		if db.IsNotFound(err) {
			return queue.Delete()
		}
		return err
	}
	_ = model.Update(ctx, &job, db.Values{"status": models.ImportRunning})
	if job.Path == nil || *job.Path == "" {
		return failImport(ctx, &job, fmt.Errorf("missing upload path"))
	}

	raw, err := storage.Use("local").Get(ctx, tenancy.FilePath(ctx, "imports/"+pathBase(*job.Path)))
	if err != nil {
		return failImport(ctx, &job, err)
	}

	reader := csv.NewReader(bytes.NewReader(raw))
	header, err := reader.Read()
	if err != nil {
		return failImport(ctx, &job, err)
	}
	cols := map[string]int{}
	for i, h := range header {
		cols[strings.ToLower(strings.TrimSpace(h))] = i
	}
	if _, ok := cols["email"]; !ok {
		return failImport(ctx, &job, fmt.Errorf("CSV must include an email column"))
	}

	var (
		okCount   int64
		failCount int64
		errBuf    bytes.Buffer
	)
	ew := csv.NewWriter(&errBuf)
	_ = ew.Write([]string{"row", "email", "error"})

	rowNum := 1
	for {
		rowNum++
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			failCount++
			_ = ew.Write(csvsafe.Row(fmt.Sprintf("%d", rowNum), "", err.Error()))
			continue
		}
		email := cell(record, cols, "email")
		name := cell(record, cols, "name")
		password := cell(record, cols, "password")
		if name == "" {
			name = email
		}
		if password == "" {
			// No shared default: these users set a password via "forgot password".
			password = str.Random(32)
		}
		_, err = actions.CreateUser(ctx, actions.UserInput{
			Name: name, Email: email, Password: password, SkipVerify: true,
		})
		if err != nil {
			failCount++
			_ = ew.Write(csvsafe.Row(fmt.Sprintf("%d", rowNum), email, err.Error()))
			continue
		}
		okCount++
	}
	ew.Flush()

	values := db.Values{
		"status": models.ImportReady,
		"rows":   okCount,
		"failed": failCount,
		"error":  nil,
	}
	if failCount > 0 {
		errName := fmt.Sprintf("import-users-%d-errors.csv", job.ID)
		if err := storage.Use("local").Put(ctx, tenancy.FilePath(ctx, "imports/"+errName), errBuf.Bytes()); err != nil {
			return failImport(ctx, &job, err)
		}
		values["error_path"] = errName
	}
	if err := model.Update(ctx, &job, values); err != nil {
		return err
	}
	_ = actions.NotifyUserPreferred(ctx, job.UserID, models.NotifyExportReady, "Import finished",
		fmt.Sprintf("Imported %d users (%d failed).", okCount, failCount))
	return nil
}

func failImport(ctx context.Context, job *models.ImportJob, err error) error {
	msg := err.Error()
	_ = model.Update(ctx, job, db.Values{"status": models.ImportFailed, "error": msg})
	return err
}

func cell(record []string, cols map[string]int, key string) string {
	i, ok := cols[key]
	if !ok || i >= len(record) {
		return ""
	}
	return strings.TrimSpace(record[i])
}

func pathBase(p string) string {
	if i := strings.LastIndexAny(p, `/\`); i >= 0 {
		return p[i+1:]
	}
	return p
}
