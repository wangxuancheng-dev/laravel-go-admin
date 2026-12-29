export type AuthUser = {
    id: number;
    name: string;
    email: string;
    avatar?: string | null;
    avatar_url?: string | null;
};

export type SharedAuth = {
    user: AuthUser | null;
    is_admin?: boolean;
    permissions: string[];
};

export type MemberAuthUser = {
    id: number;
    name: string;
    email: string;
};

export type SharedMemberAuth = {
    /** Whether this workspace has member accounts (tenant console, members feature on). */
    enabled: boolean;
    member: MemberAuthUser | null;
};

export type MenuItem = {
    title: string;
    href: string;
    icon: string;
    permission?: string;
    section?: string;
    group?: string;
    account?: boolean;
};

export type Impersonating = {
    email: string;
    name?: string;
    tenant?: string;
};

export type SharedCurrency = {
    kind?: 'fiat' | 'crypto';
    code: string;
    name: string;
    scale: number;
};

export type SharedProps = {
    name: string;
    /** Public URL of the tenant workspace logo; empty on the platform console. */
    logo_url?: string | null;
    /** The workspace's brand colour, one of brandColors' ids; empty is neutral. */
    brand_color?: string;
    /** The colour the page wears: the user's own accent, else brand_color. app.html sets it on <html>. */
    accent?: string;
    /** The signed-in user's saved choices; '' is not chosen. */
    user_preferences?: { theme: string; accent: string; timezone: string };
    /** Tenant workspace default timezone, when one was saved in Settings. */
    default_timezone?: string;
    console: 'platform' | 'tenant';
    base: string;
    /** The language the server answered in. */
    locale: string;
    demo: boolean;
    /** Offset lists stop paging past this many rows; see queryutil.MaxOffsetRows. */
    max_offset_rows: number;
    /** Shared from payments.Currencies with console pages, for every currency select. */
    currencies?: SharedCurrency[];
    menus: MenuItem[];
    unread_notifications?: number;
    auth: SharedAuth;
    member_auth?: SharedMemberAuth;
    /** Whether the user is due to sign in again, from when, and when the grace after that ends (ms). */
    sign_in?: { aged: boolean; until: number; ends: number };
    /** The workspace's privacy policy, when Settings name one. */
    privacy_url?: string;
    /** The stores that have the workspace's own app, and the newest build in each. */
    app_stores?: Partial<Record<AppStore, { url: string; build: number }>>;
    /** Whether the public /articles page has anything to read. */
    articles_page?: boolean;
    /** Whether the public /support page leads anywhere. */
    support_page?: boolean;
    impersonating?: Impersonating | null;
};

/** Where the shell builds the workspace's own app for. */
export type AppStore = 'ios' | 'google' | 'china';

export type PaginatorLink = {
    url: string | null;
    label: string;
    active: boolean;
    page?: number;
};

export type Paginator<T> = {
    data: T[];
    current_page: number;
    last_page: number;
    per_page: number;
    total: number;
    links: PaginatorLink[];
    next_page_url: string | null;
    prev_page_url: string | null;
};

/** A page of an ever-growing list, read after a cursor: no totals, only previous and next. */
export type CursorPaginator<T> = {
    data: T[];
    per_page: number;
    next_cursor: string | null;
    prev_cursor: string | null;
    next_page_url: string | null;
    prev_page_url: string | null;
};

/** A cursor list's match count (`queryutil.CursorTotal`): exact, or capped with `more` past the cap. */
export type ListTotal = number | { count: number; more: boolean };

export type Permission = {
    id: number;
    name: string;
    slug: string;
    group?: string | null;
};

export type Role = {
    id: number;
    name: string;
    slug: string;
    description?: string | null;
    data_scope?: DataScope;
    permissions?: Permission[];
};

export type DataScope = 'self' | 'department' | 'department_tree' | 'all';

export type Department = {
    id: number;
    parent_id: number | null;
    name: string;
    path: string;
    position: number;
    users_count?: number;
};

export type User = {
    id: number;
    name: string;
    email: string;
    created_at: string;
    last_active_at?: string | null;
    disabled_at?: string | null;
    two_factor_confirmed_at?: string | null;
    department_id?: number | null;
    department?: Department | null;
    roles?: Role[];
};

export type Plan = {
    id: number;
    slug: string;
    name: string;
    tier: string;
    stripe_price: string;
    pay_amount: number;
    pay_currency: string;
    pay_period_unit: string;
    pay_days: number;
    self_serve: boolean;
    sort: number;
};

export type PlanAddon = {
    id: number;
    slug: string;
    name: string;
    stripe_price: string;
    description: string;
    enabled: boolean;
    sort: number;
};

export type TenantStatus = 'pending' | 'ready' | 'suspended';

export type TenantMigrationStatus = 'current' | 'pending' | 'migrating' | 'failed';

export type TenantDomainStatus = 'pending' | 'verified';

export type TenantDomain = {
    id: number;
    host: string;
    is_primary: boolean;
    /** What the domain is set aside for; empty serves both. */
    purpose: '' | 'console' | 'public';
    status: TenantDomainStatus;
    verification_token?: string;
    verified_at?: string | null;
};

export type Tenant = {
    id: number;
    code: string;
    name: string;
    status: TenantStatus;
    plan: string;
    trial_ends_at?: string | null;
    plan_expires_at?: string | null;
    stripe_customer_id?: string | null;
    db_driver: string;
    notes?: string | null;
    migrated_at: string | null;
    schema_version?: string | null;
    migration_status?: TenantMigrationStatus;
    created_at: string;
    domains?: TenantDomain[];
    tags?: TenantTag[];
};

export type TenantTag = {
    id: number;
    tag: string;
};

export type ImpersonationToken = {
    mode?: 'token' | 'session';
    token?: string;
    token_type?: string;
    url?: string;
    expires_at?: string | null;
    tenant: string;
    email: string;
    host_hint: string;
};

export type TenantOperationKind = 'migrate' | 'backup' | 'restore' | 'delete' | 'migrate_storage';

export type TenantStorageSummary = {
    configured: boolean;
    endpoint: string;
    region: string;
    bucket: string;
    url: string;
    path_style: boolean;
};

export type TenantOperation = {
    id: number;
    tenant_id: number;
    tenant_code: string;
    kind: TenantOperationKind;
    status: 'queued' | 'running' | 'succeeded' | 'failed';
    backup: string | null;
    message: string | null;
    operator_name: string;
    started_at: string | null;
    finished_at: string | null;
    created_at: string;
};

export type ScheduledTaskRun = {
    id: number;
    task_name: string;
    started_at: string;
    finished_at: string;
    duration_ms: number;
    success: boolean;
    error: string | null;
    output?: string | null;
    trigger: 'cron' | 'manual';
    operator_id?: number | null;
    operator_name?: string | null;
};

export type ScheduledTask = {
    name: string;
    expression: string;
    description: string;
    scope: 'platform' | 'tenants';
    last_run: ScheduledTaskRun | null;
};

export type ScheduledTaskTenantRun = {
    id: number;
    run_id: number | null;
    task_name: string;
    tenant_id: number;
    tenant_code: string;
    started_at: string;
    finished_at: string;
    duration_ms: number;
    success: boolean;
    error: string | null;
    output: string | null;
};

export type TenantBackup = {
    name: string;
    size: number;
    created_at: string;
};

export type BackupPolicy = {
    disk: string;
    keep: number;
    daily: boolean;
    encrypt?: boolean;
};

export type Article = {
    id: number;
    user_id: number | null;
    title: string;
    body?: string | null;
    published: boolean;
    published_at?: string | null;
    watermark_images?: boolean;
    seo_title?: string;
    seo_description?: string;
    hide_from_search?: boolean;
    unlisted?: boolean;
    category_id?: number | null;
    category?: ArticleCategory | null;
    created_at: string;
    updated_at: string;
    user?: AuthUser | null;
};

export type ArticleCategory = {
    id: number;
    name: string;
    position: number;
    articles_count?: number;
};

export type Announcement = {
    id: number;
    author_id?: number | null;
    /** Set on a workspace's copy of a platform announcement. */
    platform_id?: number | null;
    title: string;
    body: string;
    pinned_at: string | null;
    published_at: string | null;
    read?: boolean;
    created_at: string;
    updated_at: string;
    author?: AuthUser | null;
};

export type Task = {
    id: number;
    user_id: number | null;
    title: string;
    description?: string | null;
    status: string;
    due_at?: string | null;
    created_at: string;
    updated_at: string;
    user?: AuthUser | null;
};

export type OperationLog = {
    id: number;
    user_id?: number | null;
    method: string;
    path: string;
    ip?: string | null;
    user_agent?: string | null;
    status: number;
    changes?: string | null;
    created_at: string;
    user?: AuthUser | null;
};

declare module '@inertiajs/core' {
    export interface InertiaConfig {
        flashDataType: {
            /** A success message for the console's toast. */
            status?: string;
            /** A failure message; its toast stays until dismissed. */
            error?: string;
            /** A tenant invite link the platform shows once. */
            invite_link?: string;
        };
    }
}
