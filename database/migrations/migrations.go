package migrations

import (
	"go.laravel.com/db"

	"app/internal/module"
)

var tenant = []db.Migration{
	{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
	{Name: "0001_01_01_000001_create_cache_table", Run: createCacheTable},
	{Name: "0001_01_01_000002_create_jobs_table", Run: createJobsTable},
	{Name: "2026_12_03_092957_create_roles_table", Run: createRolesTable},
	{Name: "2026_12_03_093002_create_permissions_table", Run: createPermissionsTable},
	{Name: "2026_12_03_093007_create_role_user_table", Run: createRoleUserTable},
	{Name: "2026_12_03_093012_create_permission_role_table", Run: createPermissionRoleTable},
	{Name: "2026_12_03_093019_create_operation_logs_table", Run: createOperationLogsTable},
	{Name: "2026_12_03_110000_create_personal_access_tokens_table", Run: createPersonalAccessTokensTable},
	{Name: "2026_12_04_110000_create_api_clients_table", Run: createAPIClientsTable},
	{Name: "2026_12_04_130000_create_webhook_endpoints_table", Run: createWebhookEndpointsTable},
	{Name: "2026_12_04_130001_create_notifications_table", Run: createNotificationsTable},
	{Name: "2026_12_04_140000_add_avatar_to_users_table", Run: addAvatarToUsersTable},
	{Name: "2026_12_04_160000_create_webhook_deliveries_table", Run: createWebhookDeliveriesTable},
}

var platform = []db.Migration{
	{Name: "2026_12_03_100000_create_tenants_table", Run: createTenantsTable},
	{Name: "2026_12_03_100001_create_tenant_domains_table", Run: createTenantDomainsTable},
	{Name: "2026_12_04_090000_create_tenant_operations_table", Run: createTenantOperationsTable},
	{Name: "2026_12_04_100000_add_plan_to_tenants_table", Run: addPlanToTenantsTable},
	{Name: "2026_12_04_120000_add_plan_lifecycle_to_tenants_table", Run: addPlanLifecycleToTenantsTable},
}

// Tenant is the schema of every tenant database, including registered modules' tables.
func Tenant() []db.Migration {
	return append(append([]db.Migration{}, tenant...), module.Migrations(module.Tenant)...)
}

// All builds the default database: it is the platform database when tenancy is on
// and the only tenant database when it is off, so it carries both schemas.
func All() []db.Migration {
	all := Tenant()
	all = append(all, platform...)
	return append(all, module.Migrations(module.Platform)...)
}
