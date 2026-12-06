import { describe, expect, it } from 'vite-plus/test';

import { buildDatabaseURL, emptyDatabaseConnection, forDriver } from '@/lib/database-url';

describe('buildDatabaseURL', () => {
    it('returns empty for the default SQLite choice', () => {
        expect(buildDatabaseURL(emptyDatabaseConnection())).toBe('');
    });

    it('builds a mysql URL and encodes the password', () => {
        expect(
            buildDatabaseURL({
                ...emptyDatabaseConnection(),
                driver: 'mysql',
                host: '127.0.0.1',
                port: '3306',
                database: 'tenant_acme',
                username: 'root',
                password: 'p@ss',
            }),
        ).toBe('mysql://root:p%40ss@127.0.0.1:3306/tenant_acme');
    });

    it('builds a sqlite path URL', () => {
        expect(
            buildDatabaseURL({
                ...emptyDatabaseConnection(),
                driver: 'sqlite',
                path: String.raw`storage\tenants\acme.sqlite`,
            }),
        ).toBe('sqlite:storage/tenants/acme.sqlite');
    });

    it('requires an explicit host', () => {
        expect(
            buildDatabaseURL({
                ...emptyDatabaseConnection(),
                driver: 'mysql',
                database: 'tenant_acme',
                username: 'root',
            }),
        ).toBe('');
    });
});

describe('forDriver', () => {
    it('sets mysql and postgres ports when switching drivers', () => {
        const mysql = forDriver(emptyDatabaseConnection(), 'mysql', { local: true });
        expect(mysql.port).toBe('3306');
        expect(mysql.host).toBe('127.0.0.1');

        const postgres = forDriver(mysql, 'postgres', { local: true });
        expect(postgres.port).toBe('5432');
        expect(postgres.host).toBe('127.0.0.1');
    });

    it('prefills from matching platform defaults and skips local host', () => {
        const next = forDriver(emptyDatabaseConnection(), 'mysql', {
            driver: 'mysql',
            host: 'db.internal',
            port: '3307',
            username: 'app',
            local: true,
        });
        expect(next.host).toBe('db.internal');
        expect(next.port).toBe('3307');
        expect(next.username).toBe('app');
    });

    it('does not invent a host outside local when platform defaults differ', () => {
        const next = forDriver(emptyDatabaseConnection(), 'postgres', {
            driver: 'mysql',
            host: 'db.internal',
            local: false,
        });
        expect(next.host).toBe('');
        expect(next.port).toBe('5432');
        expect(next.username).toBe('');
    });
});
