import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { createColumnHelper } from '@tanstack/react-table';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test';

import { DataTable } from '@/components/data-table';
import { useListQuery } from '@/lib/list-query';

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
