import { SelectField, TextField } from '@/components/form-fields';
import {
    buildDatabaseURL,
    defaultPort,
    emptyDatabaseConnection,
    forDriver,
    type DatabaseConnection,
    type DatabaseDefaults,
    type DatabaseDriver,
} from '@/lib/database-url';
import { useT } from '@/lib/i18n';

type Props = {
    idPrefix?: string;
    value: DatabaseConnection;
    onChange: (next: DatabaseConnection) => void;
    defaults?: DatabaseDefaults | null;
    /** When true, empty driver means a managed SQLite file. */
    allowDefault?: boolean;
    disabled?: boolean;
    error?: string;
    /** Suggested database name (e.g. tenant code). */
    databasePlaceholder?: string;
};

export function DatabaseURLFields({
    idPrefix = 'database',
    value,
    onChange,
    defaults,
    allowDefault = true,
    disabled,
    error,
    databasePlaceholder,
}: Props) {
    const t = useT();
    const driverOptions = [
        ...(allowDefault ? [{ value: 'default', label: t('SQLite file (default)') }] : []),
        { value: 'mysql', label: 'MySQL' },
        { value: 'mariadb', label: 'MariaDB' },
        { value: 'postgres', label: 'PostgreSQL' },
        { value: 'sqlite', label: t('SQLite path') },
    ];

    function setDriver(raw: string) {
        const driver = (raw === 'default' ? '' : raw) as DatabaseDriver;
        onChange(forDriver(value, driver, defaults));
    }

    function patch(partial: Partial<DatabaseConnection>) {
        onChange({ ...value, ...partial });
    }

    const selectValue = value.driver || (allowDefault ? 'default' : '');
    const portPlaceholder = defaultPort(value.driver) || undefined;
    const hostPlaceholder = defaults?.local ? '127.0.0.1' : undefined;

    return (
        <div className="space-y-4">
            <SelectField
                id={`${idPrefix}-driver`}
                label={t('Database')}
                value={selectValue}
                onChange={setDriver}
                options={driverOptions}
                disabled={disabled}
                error={error}
            />

            {value.driver === 'sqlite' ? (
                <TextField
                    id={`${idPrefix}-path`}
                    label={t('SQLite file path')}
                    className="font-mono text-xs"
                    value={value.path}
                    disabled={disabled}
                    placeholder="storage/tenants/acme.sqlite"
                    onChange={(e) => patch({ path: e.target.value })}
                />
            ) : null}

            {value.driver === 'mysql' || value.driver === 'mariadb' || value.driver === 'postgres' ? (
                <div className="grid gap-4 sm:grid-cols-2">
                    <TextField
                        id={`${idPrefix}-host`}
                        label={t('Host')}
                        value={value.host}
                        disabled={disabled}
                        placeholder={hostPlaceholder}
                        onChange={(e) => patch({ host: e.target.value })}
                    />
                    <TextField
                        id={`${idPrefix}-port`}
                        label={t('Port')}
                        value={value.port}
                        disabled={disabled}
                        placeholder={portPlaceholder}
                        onChange={(e) => patch({ port: e.target.value })}
                    />
                    <div className="sm:col-span-2">
                        <TextField
                            id={`${idPrefix}-database`}
                            label={t('Database name')}
                            value={value.database}
                            disabled={disabled}
                            placeholder={databasePlaceholder}
                            hint={t(
                                'Missing databases are created when the platform DB user can; existing ones must be empty.',
                            )}
                            onChange={(e) => patch({ database: e.target.value })}
                        />
                    </div>
                    <TextField
                        id={`${idPrefix}-username`}
                        label={t('Username')}
                        value={value.username}
                        disabled={disabled}
                        autoComplete="off"
                        onChange={(e) => patch({ username: e.target.value })}
                    />
                    <TextField
                        id={`${idPrefix}-password`}
                        label={t('Password')}
                        type="password"
                        value={value.password}
                        disabled={disabled}
                        autoComplete="new-password"
                        onChange={(e) => patch({ password: e.target.value })}
                    />
                </div>
            ) : null}
        </div>
    );
}

export { buildDatabaseURL, emptyDatabaseConnection, forDriver };
export type { DatabaseConnection, DatabaseDefaults, DatabaseDriver };
