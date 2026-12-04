import { act, cleanup, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test';

import { FILTER_DEBOUNCE_MS, listEmptyMessage, useListQuery } from '@/lib/list-query';

const get = vi.fn();
vi.mock('@inertiajs/react', () => ({ router: { get: (...args: unknown[]) => get(...args) } }));

describe('useListQuery', () => {
    beforeEach(() => {
        get.mockClear();
        vi.useFakeTimers();
    });
    afterEach(() => {
        cleanup();
        vi.useRealTimers();
    });

    it('applies a select at once, keeping fixed params and dropping empty ones', () => {
        const { result } = renderHook(() =>
            useListQuery('/users', { q: '', role_id: '', sort: 'id', dir: 'desc' }, { fixed: { trash: '1' } }),
        );
        act(() => result.current.set({ role_id: '3' }));

        expect(get).toHaveBeenCalledWith(
            '/users',
            { role_id: '3', trash: '1' },
            expect.objectContaining({ replace: true }),
        );
    });

    it('waits for typing to pause before searching', () => {
        const { result } = renderHook(() => useListQuery('/users', { q: '' }));
        act(() => result.current.set({ q: 'ad' }, true));
        act(() => result.current.set({ q: 'ada' }, true));
        expect(get).not.toHaveBeenCalled();

        act(() => {
            vi.advanceTimersByTime(FILTER_DEBOUNCE_MS);
        });
        expect(get).toHaveBeenCalledTimes(1);
        expect(get.mock.calls[0][1]).toEqual({ q: 'ada' });
    });

    it('sorts only by allowed columns and leaves the default order out of the URL', () => {
        const { result } = renderHook(() =>
            useListQuery('/users', { sort: 'id', dir: 'desc' }, { sortable: ['id', 'name'] }),
        );
        act(() => result.current.onSortingChange([{ id: 'email', desc: false }]));
        expect(get).not.toHaveBeenCalled();

        act(() => result.current.onSortingChange([{ id: 'name', desc: false }]));
        expect(get.mock.calls[0][1]).toEqual({ sort: 'name', dir: 'asc' });
    });

    it('clears filters but keeps the sort', () => {
        const { result } = renderHook(() =>
            useListQuery('/users', { q: 'ada', role_id: '3', sort: 'name', dir: 'asc' }, { sortable: ['name'] }),
        );
        expect(result.current.active).toHaveLength(2);

        act(() => result.current.clear());
        expect(get.mock.calls[0][1]).toEqual({ sort: 'name', dir: 'asc' });
        expect(result.current.active).toHaveLength(0);
    });
});

describe('listEmptyMessage', () => {
    const t = (key: string) => key;

    it('prefers filter copy, then trash, then the resource empty string', () => {
        expect(listEmptyMessage(t, { active: [['q', 'x']] }, { trash: true, empty: 'No rows.' })).toBe(
            'No results match your filters.',
        );
        expect(listEmptyMessage(t, { active: [] }, { trash: true, empty: 'No rows.' })).toBe('Trash is empty.');
        expect(listEmptyMessage(t, { active: [] }, { empty: 'No rows.' })).toBe('No rows.');
    });
});
