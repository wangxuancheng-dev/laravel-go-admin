package tenants

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// mysqlBackupExt marks a MySQL dump, so it is never replayed into Postgres
// or the other way round.
const mysqlBackupExt = ".mysql.sql"

// mysqlDump writes the database dsn names to file with mysqldump, in one
// consistent snapshot.
func mysqlDump(ctx context.Context, dsn, file string) error {
	args := []string{"--single-transaction", "--no-tablespaces", "--result-file=" + file}
	if strings.HasPrefix(dsn, "mysql://") {
		// Managed MySQL servers often run with GTIDs, whose purge statement
		// a restore would need extra privileges for.
		args = append(args, "--set-gtid-purged=OFF")
	}
	return mysqlTool(ctx, "mysqldump", dsn, nil, args...)
}

// mysqlRestore replays a dump made by mysqlDump into the database dsn names.
func mysqlRestore(ctx context.Context, dsn, file string) error {
	in, err := os.Open(file)
	if err != nil {
		return err
	}
	defer in.Close()
	return mysqlTool(ctx, "mysql", dsn, in)
}

// mysqlTool runs mysqldump or mysql against dsn. The password goes through an
// option file only this process can read, so it never shows in the process
// list.
func mysqlTool(ctx context.Context, tool, dsn string, stdin *os.File, args ...string) error {
	u, err := url.Parse(dsn)
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "tenant-mysql-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	password, _ := u.User.Password()
	options := filepath.Join(dir, "client.cnf")
	quoted := strings.NewReplacer(`\`, `\`, `"`, `\"`).Replace(password)
	if err := os.WriteFile(options, []byte("[client]\npassword=\""+quoted+"\"\n"), 0o600); err != nil {
		return err
	}

	full := []string{"--defaults-extra-file=" + options, "--host=" + u.Hostname(), "--user=" + u.User.Username()}
	if port := u.Port(); port != "" {
		full = append(full, "--port="+port)
	}
	full = append(full, args...)
	full = append(full, strings.TrimPrefix(u.Path, "/"))
	cmd := exec.CommandContext(ctx, tool, full...)
	if stdin != nil {
		cmd.Stdin = stdin
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w: %s", tool, err, strings.TrimSpace(string(out)))
	}
	return nil
}
