package migrations

import (
	"go.laravel.com/db"

	"app/internal/module"
)

var tenant = []db.Migration{
	{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
	{Name: "0001_01_01_000001_create_cache_table", Run: createCacheTable},
	{Name: "0001_01_01_000002_create_jobs_table", Run: createJobsTable},
	{Name: "2026_12_01_000100_create_roles_table", Run: createRolesTable},
	{Name: "2026_12_01_000200_create_permissions_table", Run: createPermissionsTable},
	{Name: "2026_12_01_000300_create_role_user_table", Run: createRoleUserTable},
	{Name: "2026_12_01_000400_create_permission_role_table", Run: createPermissionRoleTable},
	{Name: "2026_12_01_000500_create_operation_logs_table", Run: createOperationLogsTable},
	{Name: "2026_12_01_000600_create_security_logs_table", Run: createSecurityLogsTable},
	{Name: "2026_12_01_000700_create_personal_access_tokens_table", Run: createPersonalAccessTokensTable},
	{Name: "2026_12_01_000800_create_api_clients_table", Run: createAPIClientsTable},
	{Name: "2026_12_01_000900_create_webauthn_credentials_table", Run: createWebAuthnCredentialsTable},
	{Name: "2026_12_01_001000_create_webhook_endpoints_table", Run: createWebhookEndpointsTable},
	{Name: "2026_12_01_001100_create_webhook_deliveries_table", Run: createWebhookDeliveriesTable},
	{Name: "2026_12_01_001200_create_notifications_table", Run: createNotificationsTable},
	{Name: "2026_12_08_180000_add_notification_href", Run: addNotificationHref},
	{Name: "2026_12_01_001300_create_notification_preferences_table", Run: createNotificationPreferencesTable},
	{Name: "2026_12_01_001400_create_exports_table", Run: createExportsTable},
	{Name: "2026_12_01_001500_create_import_jobs_table", Run: createImportJobsTable},
	{Name: "2026_12_01_001600_create_ip_allowlist_entries_table", Run: createIPAllowlistEntriesTable},
	{Name: "2026_12_07_140000_rebuild_unique_among_active_indexes", Run: rebuildUniqueAmongActiveIndexes},
	{Name: "2026_12_07_141000_users_email_unique_including_trashed", Run: usersEmailUniqueIncludingTrashed},
	{Name: "2026_12_07_150000_create_departments_table", Run: createDepartmentsTable},
	{Name: "2026_12_08_160000_create_tenant_identity_table", Run: createTenantIdentityTable},
	{Name: "2026_12_13_100000_add_export_truncated", Run: addExportTruncated},
	{Name: "2026_12_13_120000_add_user_display_preferences", Run: addUserDisplayPreferences},
	{Name: "2026_12_13_130000_index_operation_logs_path", Run: indexOperationLogsPath},
	{Name: "2026_12_14_100000_add_api_client_allowed_ips", Run: addAPIClientAllowedIPs},
	{Name: "2026_12_14_120000_create_user_sessions_table", Run: createUserSessionsTable},
	{Name: "2026_12_14_140000_create_known_devices_table", Run: createKnownDevicesTable},
}

var platform = []db.Migration{
	{Name: "2026_12_01_100000_create_plans_table", Run: createPlansTable},
	{Name: "2026_12_01_100100_create_plan_entitlements_table", Run: createPlanEntitlementsTable},
	{Name: "2026_12_01_100200_create_plan_limits_table", Run: createPlanLimitsTable},
	{Name: "2026_12_01_100300_create_tenants_table", Run: createTenantsTable},
	{Name: "2026_12_01_100400_create_tenant_domains_table", Run: createTenantDomainsTable},
	{Name: "2026_12_01_100500_create_tenant_tags_table", Run: createTenantTagsTable},
	{Name: "2026_12_01_100600_create_tenant_invites_table", Run: createTenantInvitesTable},
	{Name: "2026_12_01_100700_create_tenant_operations_table", Run: createTenantOperationsTable},
	{Name: "2026_12_01_100800_create_tenant_usage_table", Run: createTenantUsageTable},
	{Name: "2026_12_01_100900_create_workflow_tables", Run: createWorkflowTables},
	{Name: "2026_12_08_000100_create_scheduled_task_runs_table", Run: createScheduledTaskRunsTable},
	{Name: "2026_12_08_100000_create_plan_addons_table", Run: createPlanAddonsTable},
	{Name: "2026_12_08_100100_create_tenant_addons_table", Run: createTenantAddonsTable},
	{Name: "2026_12_08_170000_add_plan_pay_period_unit", Run: addPlanPayPeriodUnit},
	{Name: "2026_12_08_181000_add_scheduled_task_run_output", Run: addScheduledTaskRunOutput},
	{Name: "2026_12_08_182000_create_scheduled_task_tenant_runs_table", Run: createScheduledTaskTenantRunsTable},
	{Name: "2026_12_11_100000_add_tenant_domain_verification", Run: addTenantDomainVerification},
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
