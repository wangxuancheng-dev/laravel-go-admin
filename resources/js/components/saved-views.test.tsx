import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test';

import { readSavedViews, SavedViews } from '@/components/saved-views';
import { useListQuery, type ListValues } from '@/lib/list-query';

const get = vi.fn();
vi.mock('@inertiajs/react', () => ({ router: { get: (...args: unknown[]) => get(...args) } }));

function Users({ initial }: { initial: ListValues }) {
    const list = useListQuery('/users', initial);
    return <SavedViews list={list} />;
}

describe('SavedViews', () => {
    beforeEach(() => {
        localStorage.clear();
        get.mockClear();
    });
    afterEach(cleanup);

    it('stays hidden on an unfiltered list with no views', () => {
        render(<Users initial={{ q: '', status: '' }} />);
        expect(screen.queryByRole('button', { name: 'Views' })).toBeNull();
    });

    it('saves the active filters under a name', () => {
        render(<Users initial={{ q: '', status: 'active', sort: 'name', dir: 'asc' }} />);

        fireEvent.click(screen.getByRole('button', { name: 'Views' }));
        fireEvent.change(screen.getByRole('textbox', { name: 'View name' }), { target: { value: 'Active' } });
        fireEvent.click(screen.getByRole('button', { name: 'Save view' }));

        expect(readSavedViews('/users')).toEqual([
            { name: 'Active', values: { status: 'active', sort: 'name', dir: 'asc' } },
        ]);
        // The trigger now names the matching view, beside its entry in the list.
        expect(screen.getAllByRole('button', { name: 'Active' })).toHaveLength(2);
    });

    it('applies a view by replacing every filter', () => {
        localStorage.setItem('listviews./users', JSON.stringify([{ name: 'Admins', values: { role_id: '1' } }]));
        render(<Users initial={{ q: 'ada', role_id: '', status: 'active' }} />);

        fireEvent.click(screen.getByRole('button', { name: 'Views' }));
        fireEvent.click(screen.getByRole('button', { name: 'Admins' }));

        expect(get).toHaveBeenCalledWith('/users', { role_id: '1' }, expect.anything());
    });
});
