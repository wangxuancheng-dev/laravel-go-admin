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
import { ArrowDown, ArrowUp, ArrowUpDown, Maximize2, Minimize2, RefreshCw, Settings2 } from 'lucide-react';
import {
    Fragment,
    isValidElement,
    useEffect,
    useMemo,
    useRef,
    useState,
    type CSSProperties,
    type ReactNode,
} from 'react';
import { createPortal } from 'react-dom';

import { Button } from '@/components/ui/button';
import {
    DropdownMenu,
    DropdownMenuCheckboxItem,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuLabel,
    DropdownMenuRadioGroup,
    DropdownMenuRadioItem,
    DropdownMenuSeparator,
    DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { useT } from '@/lib/i18n';
import { setTableDensity, useTableDensity, type TableDensity } from '@/lib/table-density';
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
     * Key that remembers hidden columns and column widths in localStorage (e.g.
     * `tasks`, `platform.tenants`). Tables with a toolbar default to the page path.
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
    const density = useTableDensity();
    const compact = density === 'compact';
    const selectable = Boolean(enableRowSelection);
    const showToolbar = Boolean(toolbarStart || columnSettingsKey || onRefresh);
    const settingsKey = columnSettingsKey ?? (showToolbar ? pagePathKey() : undefined);
    const visibleColumns = useMemo(() => columnsWithActionsWhenUsed(columns, data), [columns, data]);
    const [columnVisibility, setColumnVisibility] = useState<VisibilityState>(() =>
        settingsKey ? readStoredVisibility(settingsKey) : {},
    );
    const [fullscreen, setFullscreen] = useState(false);
    const widths = useColumnWidths(settingsKey);

    useEffect(() => {
        setColumnVisibility(settingsKey ? readStoredVisibility(settingsKey) : {});
    }, [settingsKey]);

    useEffect(() => {
        if (!fullscreen) return;
        const onKey = (event: KeyboardEvent) => {
            if (event.key === 'Escape') setFullscreen(false);
        };
        const { overflow } = document.body.style;
        document.body.style.overflow = 'hidden';
        document.addEventListener('keydown', onKey);
        return () => {
            document.body.style.overflow = overflow;
            document.removeEventListener('keydown', onKey);
        };
    }, [fullscreen]);

    const onColumnVisibilityChange: OnChangeFn<VisibilityState> = (updater) => {
        setColumnVisibility((prev) => {
            const next = typeof updater === 'function' ? updater(prev) : updater;
            if (settingsKey) writeStoredVisibility(settingsKey, next);
            return next;
        });
    };

    function resetColumns() {
        onColumnVisibilityChange({});
        widths.clear();
    }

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
        onColumnVisibilityChange: settingsKey ? onColumnVisibilityChange : undefined,
        state: {
            ...(rowSelection !== undefined ? { rowSelection } : {}),
            ...(sorting !== undefined ? { sorting } : {}),
            ...(settingsKey ? { columnVisibility } : {}),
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
    const toolbarElevated = Boolean(toolbarStart) && selectedCount > 0 && !fullscreen;
    const showTools = Boolean(settingsKey || onRefresh);

    const tableUi = (
        <div className={cn(fullscreen ? 'flex h-dvh flex-col gap-1.5 bg-white p-4 dark:bg-zinc-950' : 'space-y-1.5')}>
            {showToolbar ? (
                <div
                    className={cn(
                        'flex shrink-0 flex-wrap items-center gap-2',
                        toolbarElevated
                            ? 'sticky top-14 z-30 rounded-xl border border-zinc-200 bg-zinc-50 px-3 py-2 shadow-sm md:top-2 dark:border-zinc-800 dark:bg-zinc-900'
                            : 'justify-end gap-1.5',
                    )}
                >
                    {toolbarStart ? <div className="min-w-0 flex-1">{toolbarStart}</div> : null}
                    {showTools ? (
                        <div className="ml-auto flex shrink-0 flex-wrap items-center gap-1.5">
                            <Button
                                type="button"
                                variant="outline"
                                size="sm"
                                className="h-8 w-8 shrink-0 p-0"
                                aria-label={fullscreen ? t('Exit fullscreen') : t('Fullscreen')}
                                aria-pressed={fullscreen}
                                title={fullscreen ? t('Exit fullscreen') : t('Fullscreen')}
                                onClick={() => setFullscreen((open) => !open)}
                            >
                                {fullscreen ? <Minimize2 className="size-3.5" /> : <Maximize2 className="size-3.5" />}
                            </Button>
                            {settingsKey ? (
                                <DisplayMenu
                                    table={table}
                                    density={density}
                                    resized={Object.keys(widths.current).length > 0}
                                    onReset={resetColumns}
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
                    fullscreen && 'flex min-h-0 flex-1 flex-col',
                    loading && 'pointer-events-none opacity-60',
                )}
            >
                {!rows.length ? (
                    emptyState
                ) : (
                    <>
                        <div className={cn('md:hidden', fullscreen && 'min-h-0 flex-1 overflow-y-auto')}>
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
                        <Table
                            containerClassName={cn(
                                'hidden min-h-0 md:block',
                                fullscreen ? 'h-full max-h-none' : 'max-h-[calc(100vh-14rem)]',
                            )}
                        >
                            <TableHeader>
                                {table.getHeaderGroups().map((headerGroup) => (
                                    <TableRow key={headerGroup.id}>
                                        {headerGroup.headers.map((header) => {
                                            const canSort =
                                                header.column.getCanSort() &&
                                                Boolean(onSortingChange) &&
                                                (!sortableColumns || sortableColumns.includes(header.column.id));
                                            const sorted = header.column.getIsSorted();
                                            const id = header.column.id;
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
                                                    style={widthStyle(widths.current[id])}
                                                    className={cn(
                                                        'sticky top-0 z-10 bg-white shadow-[inset_0_-1px_0_var(--color-zinc-200)] dark:bg-zinc-900 dark:shadow-[inset_0_-1px_0_var(--color-zinc-800)]',
                                                        compact && 'h-8',
                                                        pinned(id),
                                                        id === 'select' && 'z-20 w-10',
                                                        id === 'actions' && 'z-20',
                                                        MONEY_COLUMN_IDS.includes(id) && 'text-right',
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
                                                    {isLockedColumn(id) ? null : (
                                                        <ResizeHandle
                                                            onResize={(width) => widths.resize(id, width)}
                                                            onCommit={widths.save}
                                                            onReset={() => widths.clear(id)}
                                                        />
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
                                                style={widthStyle(widths.current[cell.column.id])}
                                                className={cn(
                                                    compact && 'px-3 py-1.5',
                                                    cell.column.id.endsWith('_at') && 'whitespace-nowrap',
                                                    MONEY_COLUMN_IDS.includes(cell.column.id) &&
                                                        'text-right tabular-nums',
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

    if (fullscreen && typeof document !== 'undefined') {
        return createPortal(<div className="fixed inset-0 z-50">{tableUi}</div>, document.body);
    }
    return tableUi;
}

const PRIMARY_COLUMN_IDS = ['name', 'title', 'email', 'label', 'file', 'url', 'endpoint', 'code', 'path'];
/** Money columns line up on the right, so amounts compare at a glance. */
const MONEY_COLUMN_IDS = ['amount', 'refunded', 'balance_after'];
const STORAGE_PREFIX = 'datatable.columns.';
const WIDTHS_PREFIX = 'datatable.widths.';
const MIN_COLUMN_WIDTH = 60;

type ColumnWidths = Record<string, number>;

/** One key per list page, so a table without an explicit key still remembers its layout. */
function pagePathKey() {
    if (typeof window === 'undefined') return undefined;
    return `path:${window.location.pathname}`;
}

function readStoredWidths(key: string): ColumnWidths {
    try {
        const parsed = JSON.parse(localStorage.getItem(`${WIDTHS_PREFIX}${key}`) ?? '{}') as unknown;
        if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) return {};
        const out: ColumnWidths = {};
        for (const [id, value] of Object.entries(parsed)) {
            if (!isLockedColumn(id) && typeof value === 'number' && value >= MIN_COLUMN_WIDTH) out[id] = value;
        }
        return out;
    } catch {
        return {};
    }
}

function writeStoredWidths(key: string, widths: ColumnWidths) {
    try {
        if (Object.keys(widths).length === 0) localStorage.removeItem(`${WIDTHS_PREFIX}${key}`);
        else localStorage.setItem(`${WIDTHS_PREFIX}${key}`, JSON.stringify(widths));
    } catch {
        // Private mode / quota — preferences are best-effort.
    }
}

function widthStyle(width: number | undefined): CSSProperties | undefined {
    return width ? { width, minWidth: width, maxWidth: width } : undefined;
}

/**
 * Column widths the user dragged, remembered under key. resize follows the
 * pointer without writing storage; save stores the result when the drag ends.
 */
function useColumnWidths(key: string | undefined) {
    const [current, setCurrent] = useState<ColumnWidths>(() => (key ? readStoredWidths(key) : {}));
    const latest = useRef(current);

    function apply(next: ColumnWidths) {
        latest.current = next;
        setCurrent(next);
    }

    function save() {
        if (key) writeStoredWidths(key, latest.current);
    }

    useEffect(() => apply(key ? readStoredWidths(key) : {}), [key]);

    return {
        current,
        resize: (id: string, width: number) => apply({ ...latest.current, [id]: width }),
        save,
        /** Forgets one column's width, or every column's. */
        clear: (id?: string) => {
            const next = { ...latest.current };
            if (id) delete next[id];
            apply(id ? next : {});
            save();
        },
    };
}

/** Drag the header's right edge to set a width; double-click returns it to auto. */
function ResizeHandle({
    onResize,
    onCommit,
    onReset,
}: {
    onResize: (width: number) => void;
    onCommit: () => void;
    onReset: () => void;
}) {
    return (
        <div
            aria-hidden
            data-resize-handle
            className="absolute inset-y-0 right-0 w-2 cursor-col-resize touch-none select-none after:absolute after:inset-y-2 after:right-0 after:w-px after:bg-transparent hover:after:bg-zinc-300 dark:hover:after:bg-zinc-600"
            onClick={(event) => event.stopPropagation()}
            onDoubleClick={onReset}
            onPointerDown={(event) => {
                if (event.button !== 0) return;
                event.preventDefault();
                const cell = event.currentTarget.parentElement;
                if (!cell) return;
                const startX = event.clientX;
                const startWidth = cell.getBoundingClientRect().width;
                const move = (e: PointerEvent) =>
                    onResize(Math.max(MIN_COLUMN_WIDTH, Math.round(startWidth + e.clientX - startX)));
                const up = () => {
                    window.removeEventListener('pointermove', move);
                    window.removeEventListener('pointerup', up);
                    onCommit();
                };
                window.addEventListener('pointermove', move);
                window.addEventListener('pointerup', up);
            }}
        />
    );
}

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

function DisplayMenu<T>({
    table,
    density,
    resized,
    onReset,
}: {
    table: TanstackTable<T>;
    density: TableDensity;
    resized: boolean;
    onReset: () => void;
}) {
    const t = useT();
    const hideable = table.getAllColumns().filter((column) => column.getCanHide() && !isLockedColumn(column.id));
    const visibleCount = hideable.filter((column) => column.getIsVisible()).length;
    const customized = resized || visibleCount < hideable.length;

    return (
        <DropdownMenu>
            <DropdownMenuTrigger asChild>
                <Button type="button" size="sm" variant="outline" className="gap-1.5">
                    <Settings2 className="size-3.5" aria-hidden />
                    {t('Display')}
                </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="min-w-44">
                <DropdownMenuLabel>{t('Row density')}</DropdownMenuLabel>
                <DropdownMenuRadioGroup
                    value={density}
                    onValueChange={(value) => setTableDensity(value === 'compact' ? 'compact' : 'comfortable')}
                >
                    <DropdownMenuRadioItem value="comfortable" onSelect={(event) => event.preventDefault()}>
                        {t('Comfortable')}
                    </DropdownMenuRadioItem>
                    <DropdownMenuRadioItem value="compact" onSelect={(event) => event.preventDefault()}>
                        {t('Compact')}
                    </DropdownMenuRadioItem>
                </DropdownMenuRadioGroup>
                {hideable.length > 1 ? (
                    <>
                        <DropdownMenuSeparator />
                        <DropdownMenuLabel>{t('Toggle columns')}</DropdownMenuLabel>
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
                    </>
                ) : null}
                {customized ? (
                    <>
                        <DropdownMenuSeparator />
                        <DropdownMenuItem onSelect={onReset}>{t('Reset columns')}</DropdownMenuItem>
                    </>
                ) : null}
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
    if (isActionColumn(columnId))
        return 'sticky right-0 z-[1] shadow-[inset_1px_0_0_var(--color-zinc-100)] dark:shadow-[inset_1px_0_0_var(--color-zinc-800)]';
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
