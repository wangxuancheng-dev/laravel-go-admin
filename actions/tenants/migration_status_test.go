package tenants

import (
	"testing"

	"app/models"
)

func TestMigrationStatusPriority(t *testing.T) {
	version := SchemaVersion()
	current := models.Tenant{SchemaVersion: &version}
	stale := models.Tenant{}

	active := &models.TenantOperation{Status: models.OperationRunning, Kind: models.OperationMigrate}
	failed := &models.TenantOperation{Status: models.OperationFailed, Kind: models.OperationMigrate}
	ok := &models.TenantOperation{Status: models.OperationSucceeded, Kind: models.OperationMigrate}

	cases := []struct {
		name   string
		tenant models.Tenant
		op     *models.TenantOperation
		want   string
	}{
		{"migrating wins", current, active, MigrationMigrating},
		{"failed wins over stale", stale, failed, MigrationFailed},
		{"pending when fingerprint missing", stale, ok, MigrationPending},
		{"pending when fingerprint missing and no op", stale, nil, MigrationPending},
		{"current when fingerprint matches", current, ok, MigrationCurrent},
		{"current with no ops", current, nil, MigrationCurrent},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := MigrationStatus(tc.tenant, tc.op); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSchemaVersionIsStableForBuild(t *testing.T) {
	if SchemaVersion() == "" || SchemaVersion() != SchemaVersion() {
		t.Fatal("schema version should be a stable non-empty fingerprint")
	}
}
