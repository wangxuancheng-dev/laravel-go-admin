package schemautil

import (
	"testing"

	"go.laravel.com/db"
)

func TestCreateUniqueWhere(t *testing.T) {
	t.Parallel()

	cases := []struct {
		dialect db.Dialect
		want    string
	}{
		{
			db.Postgres,
			"create unique index users_email_unique on users (email) where deleted_at is null",
		},
		{
			db.SQLite,
			"create unique index users_email_unique on users (email) where deleted_at is null",
		},
		{
			db.MySQL,
			"create unique index users_email_unique on users ((case when deleted_at is null then email end))",
		},
		{
			db.MariaDB,
			"create unique index users_email_unique on users ((case when deleted_at is null then email end))",
		},
	}
	for _, tc := range cases {
		got := createUniqueWhere(tc.dialect, "users_email_unique", "users", "deleted_at is null", "email")
		if got != tc.want {
			t.Fatalf("%s:\n got %s\nwant %s", tc.dialect, got, tc.want)
		}
	}

	composite := createUniqueWhere(db.MySQL, "users_provider_provider_id_unique", "users", "deleted_at is null", "provider", "provider_id")
	wantComposite := "create unique index users_provider_provider_id_unique on users ((case when deleted_at is null then provider end), (case when deleted_at is null then provider_id end))"
	if composite != wantComposite {
		t.Fatalf("composite:\n got %s\nwant %s", composite, wantComposite)
	}
}
