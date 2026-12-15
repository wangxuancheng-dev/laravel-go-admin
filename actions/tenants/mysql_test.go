package tenants

import (
	"context"
	"strings"
	"testing"
)

func TestMysqlToolRejectsPasswordNewlines(t *testing.T) {
	t.Parallel()
	// %0A is a newline once url.Parse decodes the userinfo.
	err := mysqlTool(context.Background(), "mysqldump", "mysql://u:bad%0Amore@127.0.0.1:3306/db", "")
	if err == nil || !strings.Contains(err.Error(), "unsupported control characters") {
		t.Fatalf("got %v", err)
	}
}
