import {
    flexRender,
    getCoreRowModel,
    useReactTable,
    type Column,
    type ColumnDef,
    type OnChangeFn,
    type Row,
    type RowSelectionState,
    type SortingState,
    type Table as TanstackTable,
    type VisibilityState,
} from '@tanstack/react-table';
import { ArrowDown, ArrowUp, ArrowUpDown, Columns3, RefreshCw } from 'lucide-react';
import { Fragment, isValidElement, useEffect, useMemo, useState, type ReactNode } from 'react';

import { Button } from '@/components/ui/button';
import {
    DropdownMenu,
    DropdownMenuCheckboxItem,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuLabel,
    DropdownMenuSeparator,
    DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { useT } from '@/lib/i18n';
import { cn } from '@/lib/utils';

type DataTableProps<T> = {
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    columns: ColumnDef<T, any>[];
    data: T[];
    empty?: string;
    /** Shown under the empty message (e.g. a create button). */
    emptyAction?: ReactNode;
    /** Dims the table while a filter/sort visit is in flight. */
    loading?: boolean;
    getRowId?: (originalRow: T, index: number) => string;
    rowSelection?: RowSelectionState;
    onRowSelectionChange?: OnChangeFn<RowSelectionState>;
    enableRowSelection?: boolean | ((row: Row<T>) => boolean);
    sorting?: SortingState;
    onSortingChange?: OnChangeFn<SortingState>;
    /** Columns the server can sort by; others show no sort control. Defaults to every column. */
    sortableColumns?: string[];
    /**
     * Show a Columns menu (hide/show). Pass a stable key to remember choices in
     * localStorage (e.g. `tasks`, `platform.tenants`).
     */
    columnSettingsKey?: string;
    /** Refresh control in the toolbar above the table (preferred over `ListFilters` refresh). */
    onRefresh?: () => void;
    /**
     * Left side of the table toolbar (usually an inline `BulkBar`). Shares the
     * row with column settings / refresh so selection and tools stay on one line.
     */
    toolbarStart?: ReactNode;
};

export function DataTable<T>({
    columns,
    data,
    empty = 'No results.',
    emptyAction,
    loading = false,
    getRowId,
    rowSelection,
    onRowSelectionChange,
    enableRowSelection,
    sorting,
    onSortingChange,
    sortableColumns,
    columnSettingsKey,
    onRefresh,
    toolbarStart,
}: DataTableProps<T>) {
    const t = useT();
    const selectable = Boolean(enableRowSelection);
    const visibleColumns = useMemo(() => columnsWithActionsWhenUsed(columns, data), [columns, data]);
    const [columnVisibility, setColumnVisibility] = useState<VisibilityState>(() =>
        columnSettingsKey ? readStoredVisibility(columnSettingsKey) : {},
    );

    useEffect(() => {
        setColumnVisibility(columnSettingsKey ? readStoredVisibility(columnSettingsKey) : {});
    }, [columnSettingsKey]);

    const onColumnVisibilityChange: OnChangeFn<VisibilityState> = (updater) => {
        setColumnVisibility((prev) => {
            const next = typeof updater === 'function' ? updater(prev) : updater;
            if (columnSettingsKey) writeStoredVisibility(columnSettingsKey, next);
            return next;
        });
    };

    const table = useReactTable({
        data,
        columns: selectable ? [selectionColumn<T>(), ...visibleColumns] : visibleColumns,
        getCoreRowModel: getCoreRowModel(),
        getRowId,
        enableRowSelection,
        onRowSelectionChange,
        manualSorting: Boolean(onSortingChange),
        enableSortingRemoval: false,
        onSortingChange,
        onColumnVisibilityChange: columnSettingsKey ? onColumnVisibilityChange : undefined,
        state: {
            ...(rowSelection !== undefined ? { rowSelection } : {}),
            ...(sorting !== undefined ? { sorting } : {}),
            ...(columnSettingsKey ? { columnVisibility } : {}),
        },
    });

    const rows = table.getRowModel().rows;
    const emptyState = (
        <div className="flex flex-col items-center justify-center gap-3 py-10 text-center">
            <p className="text-sm text-zinc-500 dark:text-zinc-400">{t(empty)}</p>
            {emptyAction}
        </div>
    );

    const selectedCount = rowSelection ? Object.values(rowSelection).filter(Boolean).length : 0;
    const showToolbar = Boolean(toolbarStart || columnSettingsKey || onRefresh);
    const toolbarElevated = Boolean(toolbarStart) && selectedCount > 0;

    return (
        <div className="space-y-1.5">
            {showToolbar ? (
                <div
                    className={cn(
                        'flex flex-wrap items-center gap-2',
                        toolbarElevated
                            ? 'sticky top-14 z-30 rounded-xl border border-zinc-200 bg-zinc-50 px-3 py-2 shadow-sm md:top-2 dark:border-zinc-800 dark:bg-zinc-900'
                            : 'justify-end gap-1.5',
                    )}
                >
                    {toolbarStart ? <div className="min-w-0 flex-1">{toolbarStart}</div> : null}
                    {columnSettingsKey || onRefresh ? (
                        <div className="ml-auto flex shrink-0 flex-wrap items-center gap-1.5">
                            {columnSettingsKey ? (
                                <ColumnSettingsMenu
                                    table={table}
                                    storageKey={columnSettingsKey}
                                    onReset={onColumnVisibilityChange}
                                />
                            ) : null}
                            {onRefresh ? (
                                <Button
                                    type="button"
                                    variant="outline"
                                    size="sm"
                                    className="h-8 w-8 shrink-0 p-0"
                                    aria-label={t('Refresh')}
                                    title={t('Refresh')}
                                    disabled={loading}
                                    onClick={onRefresh}
                                >
                                    <RefreshCw className={cn('size-3.5', loading && 'animate-spin')} />
                                </Button>
                            ) : null}
                        </div>
                    ) : null}
                </div>
            ) : null}
            <div
                aria-busy={loading || undefined}
                className={cn(
                    'overflow-hidden rounded-xl border border-zinc-200 bg-white transition-opacity dark:border-zinc-800 dark:bg-zinc-900',
                    loading && 'pointer-events-none opacity-60',
                )}
            >
                {!rows.length ? (
                    emptyState
                ) : (
                    <>
                        <div className="md:hidden">
                            {selectable ? (
                                <label className="flex cursor-pointer items-center gap-2 border-b border-zinc-100 px-3 py-2 text-sm text-zinc-500 dark:border-zinc-800 dark:text-zinc-400">
                                    <SelectAllCheckbox table={table} />
                                    {t('Select all')}
                                </label>
                            ) : null}
                            <div className="divide-y divide-zinc-100 dark:divide-zinc-800">
                                {rows.map((row) => (
                                    <MobileRow key={row.id} row={row} table={table} />
                                ))}
                            </div>
                        </div>

                        {/* One scroll box for both axes, so the header and the pinned columns stay put. */}
                        <Table containerClassName="hidden max-h-[calc(100vh-14rem)] min-h-0 md:block">
                            <TableHeader>
                                {table.getHeaderGroups().map((headerGroup) => (
                                    <TableRow key={headerGroup.id}>
                                        {headerGroup.headers.map((header) => {
                                            const canSort =
                                                header.column.getCanSort() &&
                                                Boolean(onSortingChange) &&
                                                (!sortableColumns || sortableColumns.includes(header.column.id));
                                            const sorted = header.column.getIsSorted();
                                            return (
                                                <TableHead
                                                    key={header.id}
                                                    aria-sort={
                                                        canSort
                                                            ? sorted === 'asc'
                                                                ? 'ascending'
                                                                : sorted === 'desc'
                                                                  ? 'descending'
                                                                  : 'none'
                                                            : undefined
                                                    }
                                                    className={cn(
                                                        'sticky top-0 z-10 bg-white shadow-[inset_0_-1px_0_var(--color-zinc-200)] dark:bg-zinc-900 dark:shadow-[inset_0_-1px_0_var(--color-zinc-800)]',
                                                        pinned(header.column.id),
                                                        header.column.id === 'select' && 'z-20 w-10',
                                                        header.column.id === 'actions' && 'z-20',
                                                    )}
                                                >
                                                    {header.isPlaceholder ? null : (
                                                        <SortableHeader
                                                            canSort={canSort}
                                                            sorted={sorted}
                                                            onClick={header.column.getToggleSortingHandler()}
                                                        >
                                                            {flexRender(
                                                                header.column.columnDef.header,
                                                                header.getContext(),
                                                            )}
                                                        </SortableHeader>
                                                    )}
                                                </TableHead>
                                            );
                                        })}
                                    </TableRow>
                                ))}
                            </TableHeader>
                            <TableBody>
                                {rows.map((row) => (
                                    <TableRow
                                        key={row.id}
                                        className="group"
                                        data-state={row.getIsSelected() ? 'selected' : undefined}
                                    >
                                        {row.getVisibleCells().map((cell) => (
                                            <TableCell
                                                key={cell.id}
                                                className={cn(
                                                    pinned(cell.column.id),
                                                    pinned(cell.column.id) &&
                                                        'bg-white group-hover:bg-zinc-50 group-data-[state=selected]:bg-zinc-50 dark:bg-zinc-900 dark:group-hover:bg-zinc-800/50 dark:group-data-[state=selected]:bg-zinc-800/50',
                                                )}
                                            >
                                                {flexRender(cell.column.columnDef.cell, cell.getContext())}
                                            </TableCell>
                                        ))}
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    </>
                )}
            </div>
        </div>
    );
}

const PRIMARY_COLUMN_IDS = ['name', 'title', 'email', 'label', 'file', 'url', 'endpoint', 'code', 'path'];
const STORAGE_PREFIX = 'datatable.columns.';

function isActionColumn(columnId: string) {
    return columnId === 'actions' || columnId === 'retry';
}

function isLockedColumn(columnId: string) {
    return columnId === 'select' || isActionColumn(columnId);
}

function storageKeyFor(key: string) {
    return `${STORAGE_PREFIX}${key}`;
}

function readStoredVisibility(key: string): VisibilityState {
    try {
        const raw = localStorage.getItem(storageKeyFor(key));
        if (!raw) return {};
        const parsed = JSON.parse(raw) as unknown;
        if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) return {};
        const out: VisibilityState = {};
        for (const [id, value] of Object.entries(parsed)) {
            if (isLockedColumn(id)) continue;
            if (typeof value === 'boolean') out[id] = value;
        }
        return out;
    } catch {
        return {};
    }
}

function writeStoredVisibility(key: string, visibility: VisibilityState) {
    try {
        const cleaned: VisibilityState = {};
        for (const [id, value] of Object.entries(visibility)) {
            if (isLockedColumn(id) || value === true) continue;
            cleaned[id] = value;
        }
        const storageKey = storageKeyFor(key);
        if (Object.keys(cleaned).length === 0) localStorage.removeItem(storageKey);
        else localStorage.setItem(storageKey, JSON.stringify(cleaned));
    } catch {
        // Private mode / quota — preferences are best-effort.
    }
}

function columnLabel<T>(column: Column<T, unknown>): string {
    const header = column.columnDef.header;
    if (typeof header === 'string' && header.trim()) return header;
    return column.id;
}

function ColumnSettingsMenu<T>({
    table,
    storageKey,
    onReset,
}: {
    table: TanstackTable<T>;
    storageKey: string;
    onReset: OnChangeFn<VisibilityState>;
}) {
    const t = useT();
    const hideable = table.getAllColumns().filter((column) => column.getCanHide() && !isLockedColumn(column.id));
    if (!hideable.length) return null;

    const visibleCount = hideable.filter((column) => column.getIsVisible()).length;

    return (
        <DropdownMenu>
            <DropdownMenuTrigger asChild>
                <Button type="button" size="sm" variant="outline" className="gap-1.5">
                    <Columns3 className="size-3.5" aria-hidden />
                    {t('Columns')}
                </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="min-w-44">
                <DropdownMenuLabel>{t('Toggle columns')}</DropdownMenuLabel>
                <DropdownMenuSeparator />
                {hideable.map((column) => {
                    const checked = column.getIsVisible();
                    return (
                        <DropdownMenuCheckboxItem
                            key={column.id}
                            checked={checked}
                            disabled={checked && visibleCount <= 1}
                            onCheckedChange={(value) => column.toggleVisibility(Boolean(value))}
                            onSelect={(event) => event.preventDefault()}
                        >
                            {columnLabel(column)}
                        </DropdownMenuCheckboxItem>
                    );
                })}
                <DropdownMenuSeparator />
                <DropdownMenuItem
                    onSelect={() => {
                        try {
                            localStorage.removeItem(storageKeyFor(storageKey));
                        } catch {
                            // ignore
                        }
                        onReset({});
                    }}
                >
                    {t('Reset columns')}
                </DropdownMenuItem>
            </DropdownMenuContent>
        </DropdownMenu>
    );
}

/** Drop action columns that render nothing for every row (empty menus, no buttons). */
function columnsWithActionsWhenUsed<T>(
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    columns: ColumnDef<T, any>[],
    data: T[],
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
): ColumnDef<T, any>[] {
    return columns.filter((column) => {
        const id = resolveColumnId(column);
        if (!isActionColumn(id)) return true;
        if (data.length === 0) return false;
        return data.some((original, index) => !isEmptyNode(previewActionCell(column, original, index)));
    });
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any
function resolveColumnId<T>(column: ColumnDef<T, any>): string {
    if (column.id) return column.id;
    if ('accessorKey' in column && column.accessorKey != null) return String(column.accessorKey);
    return '';
}

/** Action cells typically only read `row.original`; probe without a live table instance. */
function previewActionCell<T>(
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    column: ColumnDef<T, any>,
    original: T,
    index: number,
): ReactNode {
    const cell = column.cell;
    if (cell == null) return null;
    if (typeof cell !== 'function') return cell;
    return cell({
        row: { original, index, id: String(index) },
        column: { id: resolveColumnId(column) },
        getValue: () => undefined,
        renderValue: () => undefined,
    } as never);
}

type EmptyAwareComponent = { isEmpty?: (props: never) => boolean };

function isEmptyNode(node: ReactNode): boolean {
    if (node == null || typeof node === 'boolean') return true;
    if (typeof node === 'string' || typeof node === 'number') return String(node).trim() === '';
    if (Array.isArray(node)) return node.every(isEmptyNode);
    if (isValidElement(node)) {
        if (node.type === Fragment || typeof node.type === 'string') {
            return isEmptyNode((node.props as { children?: ReactNode }).children);
        }
        // Action widgets that early-return null (hooks prevent probing the body).
        if (typeof node.type === 'function') {
            const isEmpty = (node.type as EmptyAwareComponent).isEmpty;
            if (typeof isEmpty === 'function') return isEmpty(node.props as never);
        }
        return false;
    }
    return false;
}

function pickPrimaryCell<T>(dataCells: ReturnType<Row<T>['getVisibleCells']>) {
    for (const id of PRIMARY_COLUMN_IDS) {
        const match = dataCells.find((cell) => cell.column.id === id);
        if (match) return match;
    }
    if (dataCells.length > 1 && dataCells[0].column.id === 'id') return dataCells[1];
    return dataCells[0];
}

function MobileRow<T>({ row, table }: { row: Row<T>; table: TanstackTable<T> }) {
    const cells = row.getVisibleCells();
    const selectCell = cells.find((cell) => cell.column.id === 'select');
    const actionCells = cells.filter((cell) => isActionColumn(cell.column.id));
    const dataCells = cells.filter((cell) => cell.column.id !== 'select' && !isActionColumn(cell.column.id));
    const primary = pickPrimaryCell(dataCells);
    const rest = dataCells.filter((cell) => cell.id !== primary?.id);
    const headers = table.getHeaderGroups()[0]?.headers ?? [];

    return (
        <div
            className="space-y-3 p-3 data-[state=selected]:bg-zinc-50 dark:data-[state=selected]:bg-zinc-800/50"
            data-state={row.getIsSelected() ? 'selected' : undefined}
        >
            <div className="flex items-start gap-2">
                {selectCell ? (
                    <div className="pt-0.5">
                        {flexRender(selectCell.column.columnDef.cell, selectCell.getContext())}
                    </div>
                ) : null}
                <div className="min-w-0 flex-1 text-sm font-medium break-words">
                    {primary ? flexRender(primary.column.columnDef.cell, primary.getContext()) : null}
                </div>
            </div>
            {actionCells.length > 0 ? (
                <div className="flex flex-wrap gap-2">
                    {actionCells.map((cell) => (
                        <div key={cell.id} className="min-w-0">
                            {flexRender(cell.column.columnDef.cell, cell.getContext())}
                        </div>
                    ))}
                </div>
            ) : null}
            {rest.length > 0 ? (
                <dl className="grid grid-cols-[minmax(4.5rem,32%)_1fr] gap-x-3 gap-y-2 text-sm">
                    {rest.map((cell) => {
                        const header = headers.find((item) => item.column.id === cell.column.id);
                        return (
                            <div key={cell.id} className="contents">
                                <dt className="text-zinc-500 dark:text-zinc-400">
                                    {header && !header.isPlaceholder
                                        ? flexRender(header.column.columnDef.header, header.getContext())
                                        : cell.column.id}
                                </dt>
                                <dd className="min-w-0 break-words text-zinc-900 dark:text-zinc-50">
                                    {flexRender(cell.column.columnDef.cell, cell.getContext())}
                                </dd>
                            </div>
                        );
                    })}
                </dl>
            ) : null}
        </div>
    );
}

/** Keeps the checkbox and actions columns in view while a wide table scrolls sideways. */
function pinned(columnId: string) {
    if (columnId === 'select') return 'sticky left-0 z-[1]';
    if (isActionColumn(columnId)) return 'sticky right-0 z-[1] shadow-[inset_1px_0_0_var(--color-zinc-100)]';
    return undefined;
}

function selectionColumn<T>(): ColumnDef<T, unknown> {
    return {
        id: 'select',
        enableSorting: false,
        enableHiding: false,
        header: ({ table }) => <SelectAllCheckbox table={table} />,
        cell: ({ row }) => <SelectRowCheckbox row={row} />,
    };
}

function SelectAllCheckbox<T>({ table }: { table: TanstackTable<T> }) {
    const t = useT();
    return (
        <input
            type="checkbox"
            className="size-4 rounded border-zinc-300 dark:border-zinc-600"
            aria-label={t('Select all')}
            checked={table.getIsAllPageRowsSelected()}
            ref={(el) => {
                if (el) el.indeterminate = table.getIsSomePageRowsSelected() && !table.getIsAllPageRowsSelected();
            }}
            onChange={table.getToggleAllPageRowsSelectedHandler()}
        />
    );
}

function SelectRowCheckbox<T>({ row }: { row: Row<T> }) {
    const t = useT();
    return (
        <input
            type="checkbox"
            className="size-4 rounded border-zinc-300 disabled:opacity-40 dark:border-zinc-600"
            aria-label={t('Select row')}
            checked={row.getIsSelected()}
            disabled={!row.getCanSelect()}
            onChange={row.getToggleSelectedHandler()}
        />
    );
}

function SortableHeader({
    canSort,
    sorted,
    onClick,
    children,
}: {
    canSort: boolean;
    sorted: false | 'asc' | 'desc';
    onClick?: (event: unknown) => void;
    children: ReactNode;
}) {
    if (!canSort) {
        return children;
    }

    const Icon = sorted === 'asc' ? ArrowUp : sorted === 'desc' ? ArrowDown : ArrowUpDown;

    return (
        <button
            type="button"
            className={cn(
                '-ml-1 inline-flex items-center gap-1 rounded px-1 py-0.5 hover:bg-zinc-100 hover:text-zinc-800 dark:hover:bg-zinc-800 dark:hover:text-zinc-200',
                sorted && 'text-zinc-800 dark:text-zinc-200',
            )}
            onClick={onClick}
        >
            {children}
            <Icon className="size-3.5 shrink-0 opacity-60" aria-hidden />
        </button>
    );
}
