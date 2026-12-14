# AG Grid（可选，按页）

默认列表 UI 使用 [`DataTable`](../../resources/js/components/data-table.tsx)（TanStack Table），配合 [`useListQuery`](../../resources/js/lib/list-query.ts)、[`ListFilters`](../../resources/js/components/list-filters.tsx) 与 [`Pagination`](../../resources/js/components/pagination.tsx)。该组合是 CRUD 索引的默认选择。

仅在页面需要 `DataTable` 未内置的能力时使用 AG Grid（树形数据、密集单元格编辑、重度客户端虚拟化、类 Excel 列工具）。其他列表仍用 `DataTable`。不要替换共享表格组件。

在首个真实页面需要之前，AG Grid **不是**本应用依赖。本文是那一天的操作指南。

已在 **ag-grid-react / ag-grid-community 36.x** 上验证（React 19 peer 范围包含本应用）。主版本升级时请重新查阅[安装](https://www.ag-grid.com/react-data-grid/installation/)与[模块](https://www.ag-grid.com/react-data-grid/modules/)页。

## 何时用哪个

| 需求 | 选择 |
|------|--------|
| 资源索引：筛选、排序、分页、批量操作、移动卡片 | `DataTable` |
| 树形 / 嵌套行、批量单元格编辑、电子表格密度 | 仅该页使用 AG Grid |
| 每个管理列表都「像 Vue 的 vxe-table」 | 仍用 `DataTable` — 产品形态不同 |

## 安装（仅首页）

Community（MIT）。`ag-grid-react` 会拉入 `ag-grid-community`：

```bash
npm install ag-grid-react
npm run lock:normalize
```

Enterprise 功能（部分分组 UI、Excel 导出、高级集合筛选等）需要与 `ag-grid-react` **同版本**的 `ag-grid-enterprise` 及许可证。在确有 Enterprise 需求前优先 Community。密钥放在环境变量（`VITE_AG_GRID_LICENSE_KEY`），勿入 git；传给下文 `AgGridProvider`。

## 页面形态（保留列表外壳）

对照现有索引，例如 `resources/js/pages/admin/tasks/Index.tsx`：

1. 服务端仍返回 `Paginator<T>`（或日志类游标分页器）。
2. 筛选与排序仍经 `useListQuery` 留在 URL。
3. `ListFilters`、`BulkBar`、`Pagination` 仍在网格外。
4. 仅表体从 `DataTable` 换成 AG Grid。

不要让 AG Grid 成为筛选或页码的单一真相；继续用 Inertia 访问。

### 最小页面草图（Community，v33+）

自 AG Grid 33 起，功能以模块注册。优先在网格（或挂载网格的子树）外包 `AgGridProvider`。默认主题为 Theming API（无需导入 `ag-grid.css`）。仅当刻意要 v33 前外观时使用 `theme: "legacy"` 加旧 CSS。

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

Enterprise 时注册 `AllEnterpriseModule`（同版本），在 `AgGridProvider` 上传 `licenseKey={import.meta.env.VITE_AG_GRID_LICENSE_KEY}`，且不要再用第二套注册 Community。

真实页面注意：

- 用 `list.sorting` / `list.values` 驱动初始列状态，刷新后表头与 URL 一致。
- 在 `useListQuery({ onVisit })` 里清空选择，与 Tasks 清空 TanStack `rowSelection` 相同。
- 优先用 `list.pending` / `aria-busy` 变暗，而非客户端覆盖层筛选。
- 移动端：AG Grid 桌面优先。要么在 `md:hidden` 下保留第二套布局，要么将页面视为仅桌面。
- 第二个 AG Grid 页面后再抽薄 `components/ag-grid-list.tsx` 包装；第一天不要先造。

## 适配清单

| 关注点 | 现有 API | AG Grid 挂钩 |
|---------|--------------|--------------|
| 文本 / 选择筛选 | `useListQuery` + `ListFilters` | 不变 |
| 列排序 | `list.set({ sort, dir })` | `onSortChanged` → 首个排序列 |
| 允许排序的列 | `sortable` / `tableSort.sortableColumns` | 忽略其他列 |
| 页码 / 游标 | `Pagination` + 服务端链接 | 不变 |
| 行 id | `getRowId` | `getRowId` |
| 批量操作 | `BulkBar` + 选中 id 列表 | `onSelectionChanged` → ids |
| 空状态文案 | `listEmptyMessage` | `data.length === 0` 时显示 |
| 访问进行中 | `list.pending` | 容器变暗 |

**不要**对分页 Inertia 列表启用 AG Grid 客户端筛选/排序/分页 — 那会对单页数据重复筛选。

## 主题与打包体积

- 从 `themeQuartz`（Theming API）起步。在包裹层调整圆角、边框以匹配 zinc 管理卡片。
- 仅在选择 `theme: "legacy"` 时导入网格 CSS。
- 相对 `DataTable`，AG Grid 较大。按页 import 即可；仅当路由重且稀少时再懒加载。
- 若 Inertia SSR（`npm run build:ssr`）因 `window` 失败，在仅客户端子组件后挂载网格。

## 冒烟检查（无菜单演示）

**不要**落地永久 playground 路由。验证包在本应用 React 19 工具链可解析：

```bash
npm install ag-grid-react
npm run lock:normalize
npm run types:check
```

可选：将草图贴到一次性页面，打开一次后删除。若尚未发功能，移除依赖：

```bash
npm uninstall ag-grid-react
npm run lock:normalize
```

## 许可证提醒

Community 覆盖大多数管理表格。仅在需要所列 Enterprise 模块时再预算 Enterprise。