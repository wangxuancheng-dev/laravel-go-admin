export type DatabaseDriver = '' | 'mysql' | 'mariadb' | 'postgres' | 'sqlite';

export type DatabaseConnection = {
    driver: DatabaseDriver;
    host: string;
    port: string;
    database: string;
    username: string;
    password: string;
    path: string;
};

export type DatabaseDefaults = {
    driver?: string;
    host?: string;
    port?: string;
    username?: string;
    /** When true (APP_ENV=local), empty hosts default to 127.0.0.1. */
    local?: boolean;
};

export const emptyDatabaseConnection = (): DatabaseConnection => ({
    driver: '',
    host: '',
    port: '',
    database: '',
    username: '',
    password: '',
    path: '',
});

export function defaultPort(driver: DatabaseDriver): string {
    if (driver === 'postgres') return '5432';
    if (driver === 'mysql' || driver === 'mariadb') return '3306';
    return '';
}

/**
 * Reset fields for a newly chosen driver: always use that driver's default
 * port, and fill host/user from platform hints or local 127.0.0.1.
 */
export function forDriver(
    connection: DatabaseConnection,
    driver: DatabaseDriver,
    defaults?: DatabaseDefaults | null,
): DatabaseConnection {
    const next: DatabaseConnection = { ...connection, driver };
    if (!driver || driver === 'sqlite') {
        return { ...next, port: '' };
    }

    const matched = Boolean(defaults?.driver && defaults.driver === driver);
    next.port = matched && defaults?.port ? defaults.port : defaultPort(driver);

    if (!next.host) {
        if (matched && defaults?.host) {
            next.host = defaults.host;
        } else if (defaults?.local) {
            next.host = '127.0.0.1';
        }
    }

    if (!next.username && matched && defaults?.username) {
        next.username = defaults.username;
    }

    return next;
}

export function buildDatabaseURL(connection: DatabaseConnection): string {
    const driver = connection.driver;
    if (!driver) return '';

    if (driver === 'sqlite') {
        const path = connection.path.trim();
        return path ? `sqlite:${path.replaceAll('\\', '/')}` : '';
    }

    const host = connection.host.trim();
    const port = connection.port.trim() || defaultPort(driver);
    const database = connection.database.trim().replace(/^\/+/, '');
    const username = connection.username.trim();
    const password = connection.password;
    if (!host || !database || !username || !port) return '';

    const user = encodeURIComponent(username);
    const pass = password === '' ? '' : `:${encodeURIComponent(password)}`;
    return `${driver}://${user}${pass}@${host}:${port}/${database}`;
}
