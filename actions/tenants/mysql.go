package tenants

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"go.laravel.com/process"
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
	return mysqlTool(ctx, "mysqldump", dsn, "", args...)
}

// mysqlRestore replays a dump made by mysqlDump into the database dsn names.
func mysqlRestore(ctx context.Context, dsn, file string) error {
	raw, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	return mysqlTool(ctx, "mysql", dsn, dropMySQLTables+string(raw))
}

// dropMySQLTables is dropPostgresTables for MySQL.
const dropMySQLTables = `SET FOREIGN_KEY_CHECKS = 0;
SET SESSION group_concat_max_len = 1000000;
SELECT IFNULL(CONCAT('DROP TABLE ', GROUP_CONCAT(CHAR(96), table_name, CHAR(96))), 'DO 0') INTO @drop_tables
	FROM information_schema.tables WHERE table_schema = DATABASE() AND table_type = 'BASE TABLE';
PREPARE drop_tables FROM @drop_tables;
EXECUTE drop_tables;
DEALLOCATE PREPARE drop_tables;
SET FOREIGN_KEY_CHECKS = 1;
`

// mysqlTool runs mysqldump or mysql against dsn. The password goes through an
// option file only this process can read, so it never shows in the process
// list. Timeout(0) leaves cancellation to ctx (the backup job's 30-minute
// limit).
func mysqlTool(ctx context.Context, tool, dsn, input string, args ...string) error {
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
	if strings.ContainsAny(password, "\n\r\x00") {
		return fmt.Errorf("mysql: password contains unsupported control characters")
	}
	options := filepath.Join(dir, "client.cnf")
	quoted := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(password)
	if err := os.WriteFile(options, []byte("[client]\npassword=\""+quoted+"\"\n"), 0o600); err != nil {
		return err
	}

	full := []string{"--defaults-extra-file=" + options, "--host=" + u.Hostname(), "--user=" + u.User.Username()}
	if port := u.Port(); port != "" {
		full = append(full, "--port="+port)
	}
	full = append(full, args...)
	full = append(full, strings.TrimPrefix(u.Path, "/"))

	runner := process.Timeout(0).EnsureSuccessful()
	if input != "" {
		runner = runner.Input(input)
	}
	_, err = runner.Run(ctx, tool, full...)
	return err
}
