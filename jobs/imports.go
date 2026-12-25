package jobs

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/str"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"

	"app/actions"
	"app/internal/csvsafe"
	"app/internal/i18n"
	"app/internal/loginsec"
	"app/internal/pwned"
	"app/internal/tenancy"
	"app/models"
	"app/notifications"
)

const (
	// MaxUsersCSVBytes caps a user-import CSV in the upload handler and this job.
	MaxUsersCSVBytes = 10 << 20
	// MaxUsersCSVRows caps how many data rows one import may create.
	// Paired with MaxUsersCSVBytes (~10MB); large tenants can still batch in one job.
	MaxUsersCSVRows = 50000
)

// maxUsersCSVRows is MaxUsersCSVRows, overridable in tests.
var maxUsersCSVRows = MaxUsersCSVRows

// SetMaxUsersCSVRowsForTest overrides the import row cap for tests.
func SetMaxUsersCSVRowsForTest(n int) (restore func()) {
	old := maxUsersCSVRows
	maxUsersCSVRows = n
	return func() { maxUsersCSVRows = old }
}

// ImportUsers creates users from a CSV with header name,email,password.
type ImportUsers struct {
	tenancy.ConsoleJob
	ImportID int64 `json:"import_id"`
}

func (ImportUsers) JobOptions() queue.Options {
	return queue.Options{Timeout: 10 * time.Minute, Tries: 2, UniqueFor: 30 * time.Minute}
}

func (j ImportUsers) UniqueID() string {
	return tenancy.UniqueKey(j.Tenant, strconv.FormatInt(j.ImportID, 10))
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
	job.Status = models.ImportRunning
	publishImport(ctx, job, 0)
	if job.Path == nil || *job.Path == "" {
		return failImport(ctx, &job, fmt.Errorf("missing upload path"))
	}

	raw, err := tenancy.PrivateDisk(ctx).Get(ctx, tenancy.FilePath(ctx, path.Join(models.ImportDir, pathBase(*job.Path))))
	if err != nil {
		return failImport(ctx, &job, err)
	}
	if len(raw) > MaxUsersCSVBytes {
		return failImport(ctx, &job, fmt.Errorf("import file exceeds %d bytes", MaxUsersCSVBytes))
	}

	reader := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(raw, []byte("\ufeff")))) // Excel starts UTF-8 files with a BOM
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
	ew, _ := csvsafe.NewWriter(&errBuf, []string{"row", "email", "error"})

	dataRows := 0
	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		dataRows++
		rowNum := dataRows + 1 // 1-based spreadsheet row (header is 1)
		if dataRows > maxUsersCSVRows {
			return failImport(ctx, &job, fmt.Errorf("import exceeds %d data rows", maxUsersCSVRows))
		}
		if err != nil {
			failCount++
			_ = ew.Write(fmt.Sprintf("%d", rowNum), "", err.Error())
		} else {
			row := importRow{
				Name:     cell(record, cols, "name"),
				Email:    strings.ToLower(cell(record, cols, "email")),
				Password: cell(record, cols, "password"),
			}
			if row.Name == "" {
				row.Name = row.Email
			}
			if msg, err := row.invalid(ctx); err != nil {
				return failImport(ctx, &job, err)
			} else if msg != "" {
				failCount++
				_ = ew.Write(fmt.Sprintf("%d", rowNum), row.Email, msg)
			} else {
				if row.Password == "" {
					// No shared default: these users set a password via "forgot password".
					row.Password = str.Random(32)
				}
				_, err = actions.CreateUser(ctx, actions.UserInput{
					Name: row.Name, Email: row.Email, Password: row.Password, SkipVerify: true,
				})
				if err != nil {
					failCount++
					_ = ew.Write(fmt.Sprintf("%d", rowNum), row.Email, err.Error())
				} else {
					okCount++
				}
			}
		}
		if dataRows%100 == 0 {
			publishImport(ctx, job, int64(dataRows))
		}
	}
	_ = ew.Flush()

	values := db.Values{
		"status": models.ImportReady,
		"rows":   okCount,
		"failed": failCount,
		"error":  nil,
	}
	if failCount > 0 {
		errName := fmt.Sprintf("import-users-%d-errors.csv", job.ID)
		if err := tenancy.PrivateDisk(ctx).Put(ctx, tenancy.FilePath(ctx, path.Join(models.ImportDir, errName)), errBuf.Bytes()); err != nil {
			return failImport(ctx, &job, err)
		}
		values["error_path"] = errName
	}
	if err := model.Update(ctx, &job, values); err != nil {
		return err
	}
	job.Status = models.ImportReady
	job.Rows = okCount
	job.Failed = failCount
	job.Error = nil
	publishImport(ctx, job, int64(dataRows))
	_ = actions.NotifyUser(ctx, job.UserID, notifications.Notice{
		Type:  models.NotifyExportReady,
		Title: i18n.Key("Import finished"),
		Body:  i18n.Key("Imported :ok users (:failed failed).", "ok", strconv.FormatInt(okCount, 10), "failed", strconv.FormatInt(failCount, 10)),
	})
	return nil
}

func failImport(ctx context.Context, job *models.ImportJob, err error) error {
	msg := err.Error()
	_ = model.Update(ctx, job, db.Values{"status": models.ImportFailed, "error": msg})
	job.Status = models.ImportFailed
	job.Error = &msg
	publishImport(ctx, *job, 0)
	return err
}

// importRow holds an imported user to the same rules as the users form, so an
// import can't create accounts the console itself would refuse.
type importRow struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (r *importRow) Rules() validation.Rules {
	return validation.For(r,
		rule.Field(&r.Name, rule.Required, rule.Max(100)),
		rule.Field(&r.Email, rule.Required, rule.Email, rule.Max(150), actions.EmailUnique(0)),
		rule.Field(&r.Password, rule.Password, loginsec.MinLength, pwned.NotBreached, hash.Password),
	)
}

// invalid returns the row's validation messages joined, or "" when it passes.
func (r *importRow) invalid(ctx context.Context) (string, error) {
	failures, err := validation.Validate(ctx, r)
	if err != nil || len(failures) == 0 {
		return "", err
	}
	var msgs []string
	for _, field := range failures {
		msgs = append(msgs, field.Messages...)
	}
	return strings.Join(msgs, " "), nil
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
