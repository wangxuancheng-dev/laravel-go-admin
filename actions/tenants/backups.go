package tenants

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/process"
	"go.laravel.com/storage"

	"app/internal/quota"
	"app/internal/tenancy"
	"app/models"
)

type BackupFile struct {
	Name      string    `json:"name"`
	Size      int64     `json:"size"`
	CreatedAt time.Time `json:"created_at"`
}

// backupDisk is the disk named by TENANT_BACKUP_DISK, or backups/ in tenant
// storage. Backups live at tenants/{code}/{name} on it.
func backupDisk(ctx context.Context) (*storage.Disk, error) {
	if name := tenancy.ConfigFrom(ctx).BackupDisk; name != "" {
		return storage.From(ctx).Disk(name), nil
	}
	return storage.Build(ctx, config.LocalDisk{Root: tenancy.StoragePath(ctx, "backups")})
}

func backupPath(code, name string) string {
	return path.Join("tenants", code, name)
}

// RetireBackups moves a deleted tenant's backup files aside so a later tenant
// that reuses the same code does not list or prune the old files.
func RetireBackups(ctx context.Context, code string, tenantID int64) error {
	disk, err := backupDisk(ctx)
	if err != nil {
		return err
	}
	from := path.Join("tenants", code)
	exists, err := disk.DirectoryExists(ctx, from)
	if err != nil || !exists {
		return err
	}
	dest := path.Join("tenants", fmt.Sprintf("%s.retired.%d.%d", code, tenantID, date.Now(ctx).Unix()))
	var errs []error
	for file, err := range disk.Files(ctx, from) {
		if err != nil {
			return err
		}
		if err := disk.Move(ctx, file, path.Join(dest, path.Base(file))); err != nil {
			errs = append(errs, err)
		}
	}
	if len(errs) > 0 {
		// Leave the source directory alone so unmoved files stay recoverable.
		return errors.Join(errs...)
	}
	return disk.DeleteDirectory(ctx, from)
}

// ListBackups returns the tenant's backups, newest first.
func ListBackups(ctx context.Context, code string) ([]BackupFile, error) {
	disk, err := backupDisk(ctx)
	if err != nil {
		return nil, err
	}

	backups := []BackupFile{}
	for file, err := range disk.Files(ctx, path.Join("tenants", code)) {
		if err != nil {
			return nil, err
		}
		base := path.Base(file)
		if !strings.HasSuffix(base, ".sqlite") && !strings.HasSuffix(base, ".sql") &&
			!strings.HasSuffix(base, ".sqlite.enc") && !strings.HasSuffix(base, ".sql.enc") {
			continue
		}
		meta, err := disk.Stat(ctx, file)
		if err != nil {
			return nil, err
		}
		backups = append(backups, BackupFile{Name: path.Base(file), Size: meta.Size, CreatedAt: meta.LastModified})
	}
	slices.SortFunc(backups, func(a, b BackupFile) int { return strings.Compare(b.Name, a.Name) })
	return backups, nil
}

// ErrNoBackup is returned for a backup name the tenant doesn't have.
var ErrNoBackup = errors.New("no such backup")

// ReadBackup opens one of the tenant's backups, decrypted when it was stored
// encrypted, and returns the name it should be saved under.
func ReadBackup(ctx context.Context, code, name string) (io.ReadCloser, string, error) {
	backups, err := ListBackups(ctx, code)
	if err != nil {
		return nil, "", err
	}
	if !slices.ContainsFunc(backups, func(b BackupFile) bool { return b.Name == name }) {
		return nil, "", fmt.Errorf("actions: tenant %s backup %q: %w", code, name, ErrNoBackup)
	}
	disk, err := backupDisk(ctx)
	if err != nil {
		return nil, "", err
	}
	in, err := disk.ReadStream(ctx, backupPath(code, name))
	if err != nil || !strings.HasSuffix(name, ".enc") {
		return in, name, err
	}
	defer in.Close()
	payload, err := io.ReadAll(in)
	if err != nil {
		return nil, "", err
	}
	plain, err := crypt.DecryptString(ctx, string(payload))
	if err != nil {
		return nil, "", err
	}
	return io.NopCloser(strings.NewReader(plain)), strings.TrimSuffix(name, ".enc"), nil
}

// Backup writes a consistent copy of the tenant's database to the backup
// disk, then drops backups beyond what the tenant's plan keeps. SQLite uses VACUUM INTO;
// Postgres needs pg_dump on the PATH, and MySQL mysqldump. The copy is made in
// a local temporary directory first because no tool can write to object
// storage.
func Backup(ctx context.Context, tenant *models.Tenant) (string, error) {
	dsn := tenant.DatabaseURL.Value
	disk, err := backupDisk(ctx)
	if err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp("", "tenant-backup-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)

	name := date.Now(ctx).UTC().Format("20060102-150405.000")
	if _, ok := sqlitePath(dsn); ok {
		name += ".sqlite"
		conn, err := tenancy.PoolFrom(ctx).Open(dsn)
		if err != nil {
			return "", err
		}
		if _, err := db.Exec(conn.Context(ctx), "VACUUM INTO ?", filepath.Join(tmp, name)); err != nil {
			return "", err
		}
	} else if isMySQL(dsn) {
		name += mysqlBackupExt
		if err := mysqlDump(ctx, dsn, filepath.Join(tmp, name)); err != nil {
			return "", err
		}
	} else {
		name += ".sql"
		if err := postgresTool(ctx, "pg_dump", dsn,
			"--clean", "--if-exists", "--no-owner", "--no-privileges", "--file", filepath.Join(tmp, name)); err != nil {
			return "", err
		}
	}

	local := filepath.Join(tmp, name)
	if tenancy.ConfigFrom(ctx).BackupEncrypt {
		raw, err := os.ReadFile(local)
		if err != nil {
			return "", err
		}
		payload, err := crypt.EncryptString(ctx, string(raw))
		if err != nil {
			return "", err
		}
		name += ".enc"
		if err := os.WriteFile(filepath.Join(tmp, name), []byte(payload), 0o600); err != nil {
			return "", err
		}
		local = filepath.Join(tmp, name)
	}

	file, err := os.Open(local)
	if err != nil {
		return "", err
	}
	defer file.Close()
	if err := disk.WriteStream(ctx, backupPath(tenant.Code, name), file); err != nil {
		return "", err
	}

	return name, pruneBackups(ctx, disk, tenant)
}

func pruneBackups(ctx context.Context, disk *storage.Disk, tenant *models.Tenant) error {
	code := tenant.Code
	keep := quota.ForTenant(ctx, tenant)[quota.BackupsKept]
	if keep <= 0 {
		return nil
	}
	backups, err := ListBackups(ctx, code)
	if err != nil || len(backups) <= keep {
		return err
	}
	var errs []error
	for _, old := range backups[keep:] {
		errs = append(errs, disk.Delete(ctx, backupPath(code, old.Name)))
	}
	return errors.Join(errs...)
}

// Restore replaces the tenant's data with a backup. A SQLite backup is
// copied to a new file that the tenant then points at, so every process
// switches to it on its next request instead of reading a file replaced under
// it. A Postgres dump is replayed in place with psql, in one transaction so a
// failed restore leaves the data as it was. A MySQL dump is replayed in place
// with mysql; MySQL commits each table change, so a restore that fails midway
// leaves the tables it reached restored.
func Restore(ctx context.Context, tenant *models.Tenant, name string) error {
	backups, err := ListBackups(ctx, tenant.Code)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(backups, func(b BackupFile) bool { return b.Name == name }) {
		return fmt.Errorf("actions: tenant %s has no backup %q", tenant.Code, name)
	}
	dsn := tenant.DatabaseURL.Value
	_, isSQLite := sqlitePath(dsn)
	plainName := strings.TrimSuffix(name, ".enc")
	if isSQLite != (path.Ext(plainName) == ".sqlite") || isMySQL(dsn) != strings.HasSuffix(plainName, mysqlBackupExt) {
		return fmt.Errorf("actions: %s doesn't match the tenant's database driver", name)
	}

	disk, err := backupDisk(ctx)
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "tenant-restore-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	source := filepath.Join(tmp, plainName)
	if err := download(ctx, disk, backupPath(tenant.Code, name), source); err != nil {
		return err
	}
	if strings.HasSuffix(name, ".enc") {
		payload, err := os.ReadFile(source)
		if err != nil {
			return err
		}
		plain, err := crypt.DecryptString(ctx, string(payload))
		if err != nil {
			return err
		}
		if err := os.WriteFile(source, []byte(plain), 0o600); err != nil {
			return err
		}
	}
	if isSQLite {
		if err := checkTenantDatabase(ctx, "sqlite:"+filepath.ToSlash(source), tenant); err != nil {
			return fmt.Errorf("actions: backup %q does not belong to tenant %s: %w", name, tenant.Code, err)
		}
	} else if err := checkSQLBackupIdentity(source, tenant); err != nil {
		return fmt.Errorf("actions: backup %q does not belong to tenant %s: %w", name, tenant.Code, err)
	}
	if isMySQL(dsn) {
		if err := mysqlRestore(ctx, dsn, source); err != nil {
			return err
		}
		return clearSchemaVersion(ctx, tenant)
	}
	if !isSQLite {
		if err := postgresTool(ctx, "psql", dsn, "--quiet", "--single-transaction", "--set", "ON_ERROR_STOP=1",
			"--command", dropPostgresTables, "--file", source); err != nil {
			return err
		}
		return clearSchemaVersion(ctx, tenant)
	}

	restored, err := newSQLiteDatabase(ctx, tenant.Code, date.Now(ctx).UTC().Format("20060102150405"))
	if err != nil {
		return err
	}
	target, _ := sqlitePath(restored)
	if err := copyFile(source, target); err != nil {
		_ = removeSQLite(target)
		return err
	}
	if err := model.Update(tenancy.Platform(ctx), tenant, db.Values{
		"database_url":   restored,
		"schema_version": nil,
	}); err != nil {
		return err
	}
	tenant.DatabaseURL = crypt.NewEncrypted(restored)
	tenant.SchemaVersion = nil
	forgetTenant(ctx, *tenant)

	// The old file stays until PruneOrphanDatabases removes it a day
	// later: a process that read the tenant before the change may still open
	// it, and SQLite would recreate a deleted file empty.
	return tenancy.PoolFrom(ctx).Close(dsn)
}

// checkSQLBackupIdentity confirms a pg_dump/mysqldump file carries this
// tenant's identity stamp before we replay it over live data.
func checkSQLBackupIdentity(path string, tenant *models.Tenant) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	body := string(raw)
	if !strings.Contains(body, "tenant_identity") {
		return errors.New("no tenant identity stamp")
	}
	id := strconv.FormatInt(tenant.ID, 10)
	// COPY rows use tabs; INSERT forms vary by tool and quoting.
	for _, marker := range []string{
		"\t" + id + "\t" + tenant.Code + "\t",
		"(" + id + ",'" + tenant.Code + "'",
		"(" + id + ", '" + tenant.Code + "'",
		"," + id + ",'" + tenant.Code + "'",
		"," + id + ", '" + tenant.Code + "'",
	} {
		if strings.Contains(body, marker) {
			return nil
		}
	}
	return fmt.Errorf("database belongs to another tenant, not %s", tenant.Code)
}

func download(ctx context.Context, disk *storage.Disk, from, to string) error {
	in, err := disk.ReadStream(ctx, from)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// dropPostgresTables empties the schema before a dump is replayed: the dump
// only replaces its own tables, and one a later version added would stop that
// version's migration from creating it again. Extensions keep theirs.
const dropPostgresTables = `DO $$ DECLARE t text; BEGIN
	FOR t IN SELECT format('%I.%I', current_schema(), c.relname) FROM pg_class c
		WHERE c.relnamespace = current_schema()::regnamespace AND c.relkind IN ('r', 'p')
		AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.classid = 'pg_class'::regclass AND d.objid = c.oid AND d.deptype = 'e')
	LOOP EXECUTE 'DROP TABLE IF EXISTS ' || t || ' CASCADE'; END LOOP;
END $$`

// postgresTool runs pg_dump or psql against dsn, passing the password through
// the environment so it never shows in the process list. Timeout(0) leaves
// cancellation to ctx (the backup job's 30-minute limit).
func postgresTool(ctx context.Context, tool, dsn string, args ...string) error {
	u, err := url.Parse(dsn)
	if err != nil {
		return err
	}
	password, _ := u.User.Password()
	u.User = url.User(u.User.Username())

	_, err = process.Timeout(0).
		EnsureSuccessful().
		Env("PGPASSWORD", password).
		Run(ctx, tool, append([]string{"--dbname", u.String()}, args...)...)
	return err
}
