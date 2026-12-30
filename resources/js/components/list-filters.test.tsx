import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test';

import { FoldedFilters, ListFilters } from '@/components/list-filters';
import { useListQuery, type ListValues } from '@/lib/list-query';

vi.mock('@inertiajs/react', () => ({ router: { get: vi.fn() } }));

function Users({ initial = { status: '', note: '' }, name = 'users' }: { initial?: ListValues; name?: string }) {
    const list = useListQuery('/users', initial);
    return (
        <ListFilters list={list} fields={{ status: { label: 'Status' }, note: { label: 'Note' } }}>
            <input aria-label="Status filter" />
            <FoldedFilters list={name}>
                <input aria-label="Note filter" />
            </FoldedFilters>
        </ListFilters>
    );
}

function Searchable({ initial }: { initial: ListValues }) {
    const list = useListQuery('/users', initial);
    return <ListFilters list={list} search="q" fields={{ status: { label: 'Status' } }} />;
}

describe('ListFilters', () => {
    afterEach(cleanup);

    it('shows a chip for each filter but not for the search', () => {
        render(<Searchable initial={{ q: 'ada', status: 'active' }} />);
        expect(screen.getByRole('searchbox')).toHaveProperty('value', 'ada');
        expect(screen.getByText(/active/)).toBeTruthy();
        expect(screen.queryByText(/ada/)).toBeNull();
        expect(screen.getAllByRole('button', { name: /Remove filter/ })).toHaveLength(1);
    });
});

describe('filters on a phone', () => {
    afterEach(cleanup);

    it('waits behind a button', () => {
        render(<Users />);
        const button = screen.getByRole('button', { name: 'Filters' });
        expect(button.getAttribute('aria-expanded')).toBe('false');
        fireEvent.click(button);
        expect(button.getAttribute('aria-expanded')).toBe('true');
    });
});

describe('FoldedFilters', () => {
    beforeEach(() => localStorage.clear());
    afterEach(cleanup);

    it('folds its filters until asked for', () => {
        render(<Users />);
        expect(screen.getByLabelText('Status filter')).toBeTruthy();
        expect(screen.queryByLabelText('Note filter')).toBeNull();

        fireEvent.click(screen.getByRole('button', { name: 'Show more' }));
        expect(screen.getByLabelText('Note filter')).toBeTruthy();

        fireEvent.click(screen.getByRole('button', { name: 'Show less' }));
        expect(screen.queryByLabelText('Note filter')).toBeNull();
    });

    it('remembers the choice for each list', () => {
        render(<Users />);
        fireEvent.click(screen.getByRole('button', { name: 'Show more' }));
        cleanup();

        render(<Users />);
        expect(screen.getByLabelText('Note filter')).toBeTruthy();
        cleanup();

        render(<Users name="orders" />);
        expect(screen.queryByLabelText('Note filter')).toBeNull();
    });

    it('keeps the chip of a folded filter in use', () => {
        render(<Users initial={{ status: '', note: 'vip' }} />);
        expect(screen.queryByLabelText('Note filter')).toBeNull();
        expect(screen.getByText(/vip/)).toBeTruthy();
    });
});
