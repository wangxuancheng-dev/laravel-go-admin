# AG Grid (optional, per page)

Default list UIs use [`DataTable`](../resources/js/components/data-table.tsx) (TanStack Table) with [`useListQuery`](../resources/js/lib/list-query.ts), [`ListFilters`](../resources/js/components/list-filters.tsx), and [`Pagination`](../resources/js/components/pagination.tsx). That stack is the right default for CRUD indexes.

Use AG Grid only on pages that need capabilities `DataTable` does not ship (tree data, dense cell editing, heavy client virtualization, Excel-like column tooling). Keep other lists on `DataTable`. Do not replace the shared table.

AG Grid is **not** a dependency of this app until the first real page needs it. This doc is the playbook for that day.

Verified against **ag-grid-react / ag-grid-community 36.x** (React 19 peer range includes this app). Re-check the [installation](https://www.ag-grid.com/react-data-grid/installation/) and [modules](https://www.ag-grid.com/react-data-grid/modules/) pages when bumping majors.

## When to use which

| Need | Choice |
|------|--------|
| Resource index: filters, sort, page, bulk actions, mobile cards | `DataTable` |
| Tree / nested rows, batch cell edit, spreadsheet density | AG Grid on that page only |
| “Looks like Vue’s vxe-table” for every admin list | Still `DataTable` — different product shape |

## Install (first page only)

Community (MIT). `ag-grid-react` pulls in `ag-grid-community`:

```bash
npm install ag-grid-react
npm run lock:normalize
```

Enterprise features (some grouping UIs, Excel export, advanced set filters, etc.) need `ag-grid-enterprise` at the **same version** as `ag-grid-react`, plus a license. Prefer Community until a concrete Enterprise feature is required. Store the key in env (`VITE_AG_GRID_LICENSE_KEY`), never in git; pass it into `AgGridProvider` (below).

## Page shape (keep the list shell)

Mirror an existing index such as `resources/js/pages/admin/tasks/Index.tsx`:

1. Server still returns a `Paginator<T>` (or cursor paginator for logs).
2. Filters and sort stay in the URL via `useListQuery`.
3. `ListFilters`, `BulkBar`, and `Pagination` stay outside the grid.
4. Only the table body swaps from `DataTable` to AG Grid.

Do not turn AG Grid into the source of truth for filters or page number; keep Inertia visits.

### Minimal page sketch (Community, v33+)

From AG Grid 33 onward, features register as modules. Prefer `AgGridProvider` around the grid (or the part of the tree that mounts grids). Default theming is the Theming API (no `ag-grid.css` import). Use `theme: "legacy"` plus the old CSS files only if you deliberately want the pre-33 look.

```tsx
import { AllCommunityModule, themeQuartz, type ColDef, type SelectionChangedEvent, type SortChangedEvent } from 'ag-grid-community';
import { AgGridProvider, AgGridReact } from 'ag-grid-react';
import { useMemo, useState } from 'react';

import { ListFilters } from '@/components/list-filters';
import { Page } from '@/components/page';
import { Pagination } from '@/components/pagination';
import { useT } from '@/lib/i18n';
import { listEmptyMessage, useListQuery } from '@/lib/list-query';
import type { Paginator } from '@/types';

type Row = { id: number; title: string; status: string };

const gridModules = [AllCommunityModule];

export default function ExampleIndex({
    rows,
    q = '',
}: {
    rows: Paginator<Row>;
    q?: string;
}) {
    const t = useT();
    const [selectedIds, setSelectedIds] = useState<number[]>([]);
    const list = useListQuery('/example', { q }, {
        sortable: ['title', 'status'],
        onVisit: () => setSelectedIds([]),
    });

    const columnDefs = useMemo<ColDef<Row>[]>(
        () => [
            { field: 'id', width: 88, sortable: false },
            { field: 'title', flex: 1 },
            { field: 'status', width: 120 },
        ],
        [],
    );

    function onSortChanged(event: SortChangedEvent<Row>) {
        const col = event.api.getColumnState().find((c) => c.sort);
        if (!col?.colId || !list.tableSort.sortableColumns?.includes(col.colId)) return;
        list.set({ sort: col.colId, dir: col.sort === 'asc' ? 'asc' : 'desc' });
    }

    function onSelectionChanged(event: SelectionChangedEvent<Row>) {
        setSelectedIds(event.api.getSelectedRows().map((r) => r.id));
    }

    return (
        <Page title="Example">
            <div className="space-y-4">
                <ListFilters list={list} search="q" />
                {/* selectedIds → BulkBar when the page has bulk actions */}
                <div
                    className="h-[min(32rem,calc(100vh-14rem))] w-full overflow-hidden rounded-xl border border-zinc-200 dark:border-zinc-800"
                    aria-busy={list.pending || undefined}
                >
                    <AgGridProvider modules={gridModules}>
                        <AgGridReact<Row>
                            theme={themeQuartz}
                            rowData={rows.data}
                            columnDefs={columnDefs}
                            getRowId={(p) => String(p.data.id)}
                            rowSelection={{ mode: 'multiRow' }}
                            sortingOrder={['asc', 'desc']}
                            onSortChanged={onSortChanged}
                            onSelectionChanged={onSelectionChanged}
                            suppressMultiSort
                            animateRows={false}
                        />
                    </AgGridProvider>
                </div>
                {!rows.data.length ? (
                    <p className="text-sm text-zinc-500">
                        {listEmptyMessage(t, list, { empty: t('No results.') })}
                    </p>
                ) : null}
                <Pagination paginator={rows} />
            </div>
        </Page>
    );
}
```

For Enterprise, register `AllEnterpriseModule` (same version), pass `licenseKey={import.meta.env.VITE_AG_GRID_LICENSE_KEY}` on `AgGridProvider`, and keep Community out of a second registry.

Notes for a real page:

- Drive initial sort from `list.sorting` / `list.values` into column state so the header matches the URL after refresh.
- Clear selection in `useListQuery({ onVisit })` the same way Tasks clears TanStack `rowSelection`.
- Prefer dimming via `list.pending` / `aria-busy` over client-side overlay filters.
- Mobile: AG Grid is desktop-first. Either keep a second layout under `md:hidden`, or treat the page as desktop-only.
- After the second AG Grid page, extract a thin `components/ag-grid-list.tsx` wrapper; do not invent one on day one.

## Adapter checklist

| Concern | Existing API | AG Grid hook |
|---------|--------------|--------------|
| Text / select filters | `useListQuery` + `ListFilters` | unchanged |
| Column sort | `list.set({ sort, dir })` | `onSortChanged` → first sorted column |
| Allowed sort columns | `sortable` / `tableSort.sortableColumns` | ignore other columns |
| Page / cursor | `Pagination` + server links | unchanged |
| Row ids | `getRowId` | `getRowId` |
| Bulk actions | `BulkBar` + selected id list | `onSelectionChanged` → ids |
| Empty copy | `listEmptyMessage` | show when `data.length === 0` |
| Visit in flight | `list.pending` | dim container |

Do **not** enable AG Grid client-side filter/sort/pagination for paged Inertia lists — that double-filters one page of rows.

## Theming and bundle

- Start with `themeQuartz` (Theming API). Tune chrome (radius, border) on the wrapper to match zinc admin cards.
- Import grid CSS only if you opt into `theme: "legacy"`.
- AG Grid is large relative to `DataTable`. Per-page import is enough; lazy-load only if the route is heavy and rare.
- If Inertia SSR (`npm run build:ssr`) fails on `window`, mount the grid behind a client-only child.

## Smoke check (no menu demo)

Do **not** land a permanent playground route. To verify packages resolve with this app’s React 19 toolchain:

```bash
npm install ag-grid-react
npm run lock:normalize
npm run types:check
```

Optionally paste the sketch into a throwaway page, open it once, then delete the page. If you are not shipping the feature yet, remove the dependency:

```bash
npm uninstall ag-grid-react
npm run lock:normalize
```

## License reminder

Community covers most admin grids. Budget for Enterprise only when you need a listed Enterprise module.
