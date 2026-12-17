import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { createColumnHelper } from '@tanstack/react-table';
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vite-plus/test';

import { DataTable } from '@/components/data-table';
import { useListQuery } from '@/lib/list-query';
import { setTableDensity } from '@/lib/table-density';

const get = vi.fn();
vi.mock('@inertiajs/react', () => ({
    router: { get: (...args: unknown[]) => get(...args) },
}));

type Row = { id: number; name: string; email: string };
const column = createColumnHelper<Row>();
const columns = [
    column.accessor('id', { header: 'ID' }),
    column.accessor('name', { header: 'Name' }),
    column.accessor('email', { header: 'Email' }),
];
const rows: Row[] = [
    { id: 2, name: 'Bea', email: 'b@example.com' },
    { id: 1, name: 'Ada', email: 'a@example.com' },
];

function UsersTable({ sort = 'id', dir = 'desc' }: { sort?: string; dir?: string }) {
    const list = useListQuery('/users', { sort, dir }, { sortable: ['id', 'name'] });
    return <DataTable columns={columns} data={rows} {...list.tableSort} />;
}

function openColumnsMenu() {
    const trigger = screen.getByRole('button', { name: 'Display' });
    fireEvent.pointerDown(trigger, { button: 0, ctrl: 0 });
    fireEvent.click(trigger);
    return screen.getByRole('menu');
}

beforeAll(() => {
    // Radix menus rely on pointer capture APIs that jsdom does not implement.
    Object.defineProperty(HTMLElement.prototype, 'hasPointerCapture', {
        configurable: true,
        value: () => false,
    });
    Object.defineProperty(HTMLElement.prototype, 'setPointerCapture', {
        configurable: true,
        value: () => undefined,
    });
    Object.defineProperty(HTMLElement.prototype, 'releasePointerCapture', {
        configurable: true,
        value: () => undefined,
    });
    Object.defineProperty(HTMLElement.prototype, 'scrollIntoView', {
        configurable: true,
        value: () => undefined,
    });
});

describe('DataTable sorting', () => {
    beforeEach(() => get.mockClear());
    afterEach(cleanup);

    it('asks the server for the new order when a header is clicked', () => {
        render(<UsersTable />);

        fireEvent.click(screen.getByRole('button', { name: /Name/ }));

        expect(get).toHaveBeenCalledWith('/users', { sort: 'name', dir: 'asc' }, expect.anything());
    });

    it('flips the direction of the column already sorted', () => {
        render(<UsersTable sort="name" dir="asc" />);

        fireEvent.click(screen.getByRole('button', { name: /Name/ }));

        expect(get).toHaveBeenCalledWith('/users', { sort: 'name', dir: 'desc' }, expect.anything());
    });

    it('keeps rows in the order the server sent them', () => {
        render(<UsersTable sort="name" dir="asc" />);

        const cells = screen.getAllByRole('cell').map((cell) => cell.textContent);
        expect(cells.slice(0, 3)).toEqual(['2', 'Bea', 'b@example.com']);
    });

    it('offers no sort control on columns the server cannot sort', () => {
        render(<UsersTable />);

        expect(screen.queryByRole('button', { name: /Email/ })).toBeNull();
    });
});

describe('DataTable fullscreen', () => {
    afterEach(cleanup);

    it('opens and closes over the page, and Esc exits', () => {
        render(<DataTable columns={columns} data={rows} onRefresh={() => {}} />);

        fireEvent.click(screen.getByRole('button', { name: 'Fullscreen' }));
        expect(screen.getByRole('button', { name: 'Exit fullscreen' }).getAttribute('aria-pressed')).toBe('true');

        fireEvent.keyDown(document, { key: 'Escape' });
        expect(screen.getByRole('button', { name: 'Fullscreen' }).getAttribute('aria-pressed')).toBe('false');
    });
});

describe('DataTable column settings', () => {
    afterEach(() => {
        cleanup();
        localStorage.clear();
    });

    it('hides a column from the menu and remembers it', () => {
        const refresh = vi.fn();
        render(<DataTable columns={columns} data={rows} columnSettingsKey="test.users" onRefresh={refresh} />);

        fireEvent.click(screen.getByRole('button', { name: 'Refresh' }));
        expect(refresh).toHaveBeenCalled();

        const menu = openColumnsMenu();
        fireEvent.click(within(menu).getByRole('menuitemcheckbox', { name: 'Email' }));

        expect(screen.queryByRole('columnheader', { name: 'Email' })).toBeNull();
        expect(localStorage.getItem('datatable.columns.test.users')).toContain('"email":false');
    });

    it('restores hidden columns from localStorage', () => {
        localStorage.setItem('datatable.columns.test.users', JSON.stringify({ email: false }));

        render(<DataTable columns={columns} data={rows} columnSettingsKey="test.users" />);

        expect(screen.queryByRole('columnheader', { name: 'Email' })).toBeNull();
        expect(screen.getByRole('columnheader', { name: 'Name' })).toBeTruthy();
    });

    it('keeps actions out of the columns menu', () => {
        const withActions = [
            ...columns,
            column.display({
                id: 'actions',
                header: 'Actions',
                cell: () => <button type="button">Edit</button>,
            }),
        ];

        render(<DataTable columns={withActions} data={rows} columnSettingsKey="test.users" />);

        const menu = openColumnsMenu();

        expect(within(menu).queryByRole('menuitemcheckbox', { name: 'Actions' })).toBeNull();
        // Menu open sets aria-hidden on the table; actions still render on each row.
        expect(screen.getAllByRole('button', { name: 'Edit', hidden: true }).length).toBeGreaterThan(0);
    });
});

describe('DataTable display settings', () => {
    beforeEach(() => localStorage.clear());
    afterEach(() => {
        cleanup();
        setTableDensity('comfortable');
    });

    it('switches every table to compact rows and remembers it', () => {
        render(<DataTable columns={columns} data={rows} onRefresh={() => {}} />);

        const menu = openColumnsMenu();
        fireEvent.click(within(menu).getByRole('menuitemradio', { name: 'Compact' }));

        expect(localStorage.getItem('datatable.density')).toBe('compact');
        expect(screen.getAllByRole('cell', { hidden: true })[0].className).toContain('py-1.5');
    });

    it('remembers a dragged column width and forgets it on double-click', () => {
        render(<DataTable columns={columns} data={rows} columnSettingsKey="test.users" />);

        const handle = screen
            .getByRole('columnheader', { name: 'Name' })
            .querySelector('[data-resize-handle]') as HTMLElement;
        fireEvent.pointerDown(handle, { button: 0, clientX: 100 });
        fireEvent.pointerMove(window, { clientX: 300 });
        fireEvent.pointerUp(window);

        expect(screen.getByRole('columnheader', { name: 'Name' }).style.width).toBe('200px');
        expect(localStorage.getItem('datatable.widths.test.users')).toBe('{"name":200}');

        fireEvent.doubleClick(handle);

        expect(screen.getByRole('columnheader', { name: 'Name' }).style.width).toBe('');
        expect(localStorage.getItem('datatable.widths.test.users')).toBeNull();
    });
});

describe('DataTable actions column', () => {
    afterEach(cleanup);

    it('hides the actions column when every row has no buttons', () => {
        const withEmptyActions = [
            ...columns,
            column.display({
                id: 'actions',
                header: 'Actions',
                cell: () => <div className="flex gap-2">{null}</div>,
            }),
        ];

        render(<DataTable columns={withEmptyActions} data={rows} />);

        expect(screen.queryByRole('columnheader', { name: 'Actions' })).toBeNull();
    });

    it('keeps the actions column when at least one row has a button', () => {
        const withSomeActions = [
            ...columns,
            column.display({
                id: 'actions',
                header: 'Actions',
                cell: ({ row }) =>
                    row.original.id === 1 ? (
                        <button type="button">Edit</button>
                    ) : (
                        <div className="flex gap-2">{null}</div>
                    ),
            }),
        ];

        render(<DataTable columns={withSomeActions} data={rows} />);

        expect(screen.getByRole('columnheader', { name: 'Actions' })).toBeTruthy();
        expect(screen.getAllByRole('button', { name: 'Edit' }).length).toBeGreaterThan(0);
    });

    it('hides actions when a component marks itself empty via isEmpty', () => {
        function ActionWidget({ show }: { show: boolean }) {
            if (!show) return null;
            return <button type="button">Retry</button>;
        }
        ActionWidget.isEmpty = (props: { show: boolean }) => !props.show;

        const withWidget = [
            ...columns,
            column.display({
                id: 'actions',
                header: 'Actions',
                cell: () => <ActionWidget show={false} />,
            }),
        ];

        render(<DataTable columns={withWidget} data={rows} />);

        expect(screen.queryByRole('columnheader', { name: 'Actions' })).toBeNull();
    });
});
