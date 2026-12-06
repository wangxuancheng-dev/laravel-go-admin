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
	{Name: "2026_12_04_160000_create_webhook_deliveries_table", Run: createWebhookDeliveriesTable},
	{Name: "2026_12_04_180200_create_exports_table", Run: createExportsTable},
	{Name: "2026_12_04_180300_create_notification_preferences_table", Run: createNotificationPreferencesTable},
	{Name: "2026_12_04_200000_create_security_logs_table", Run: createSecurityLogsTable},
	{Name: "2026_12_04_200100_create_webauthn_credentials_table", Run: createWebAuthnCredentialsTable},
	{Name: "2026_12_04_210100_create_ip_allowlist_entries_table", Run: createIPAllowlistEntriesTable},
	{Name: "2026_12_04_210200_create_import_jobs_table", Run: createImportJobsTable},
	{Name: "2026_12_06_150000_add_last_active_at_to_users_table", Run: addLastActiveAtToUsersTable},
	{Name: "2026_12_06_160000_add_session_version_to_users_table", Run: addSessionVersionToUsersTable},
	{Name: "2026_12_06_170000_add_disabled_at_to_users_table", Run: addDisabledAtToUsersTable},
}

var platform = []db.Migration{
	{Name: "2026_12_03_100000_create_tenants_table", Run: createTenantsTable},
	{Name: "2026_12_03_100001_create_tenant_domains_table", Run: createTenantDomainsTable},
	{Name: "2026_12_03_100002_create_tenant_tags_table", Run: createTenantTagsTable},
	{Name: "2026_12_04_090000_create_tenant_operations_table", Run: createTenantOperationsTable},
	{Name: "2026_12_04_210300_create_plan_entitlements_table", Run: createPlanEntitlementsTable},
	{Name: "2026_12_04_220000_create_tenant_invites_table", Run: createTenantInvitesTable},
	{Name: "2026_12_04_230000_create_plan_quotas_table", Run: createPlanQuotasTable},
	{Name: "2026_12_05_100000_create_tenant_usage_table", Run: createTenantUsageTable},
	{Name: "2026_12_05_130000_create_workflow_tables", Run: createWorkflowTables},
	{Name: "2026_12_06_180000_add_plan_limits_to_plan_quotas_table", Run: addPlanLimitsToPlanQuotasTable},
	{Name: "2026_12_06_180100_reset_plan_entitlements", Run: resetPlanEntitlements},
	{Name: "2026_12_06_190000_create_plan_limits_table", Run: createPlanLimitsTable},
	{Name: "2026_12_06_190100_add_enabled_to_plan_entitlements_table", Run: addEnabledToPlanEntitlementsTable},
	{Name: "2026_12_06_200000_create_plans_table", Run: createPlansTable},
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
