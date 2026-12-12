import { cleanup, render, screen } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, describe, expect, it, vi } from 'vite-plus/test';

import { Pagination } from '@/components/pagination';
import { setLocale } from '@/lib/i18n';
import type { Paginator, PaginatorLink } from '@/types';

vi.mock('@inertiajs/react', () => ({
    usePage: () => ({ props: { max_offset_rows: 150 } }),
    router: { get: vi.fn() },
    Link: ({ href, children }: { href: string; children: ReactNode }) => <a href={href}>{children}</a>,
}));

function page(current: number, last: number, perPage = 15): Paginator<never> {
    const url = (n: number) => `/users?page=${n}`;
    const numbers: PaginatorLink[] = [1, 2, null, current - 1, current, current + 1, null, last - 1, last]
        .filter((n, i, all) => n === null || (n >= 1 && n <= last && all.indexOf(n) === i))
        .map((n) =>
            n === null
                ? { url: null, label: '...', active: false }
                : { url: url(n), label: String(n), page: n, active: n === current },
        );
    return {
        data: [],
        current_page: current,
        last_page: last,
        per_page: perPage,
        total: last * perPage,
        links: [
            { url: null, label: '&laquo; Previous', active: false },
            ...numbers,
            { url: null, label: 'Next &raquo;', active: false },
        ],
        prev_page_url: current > 1 ? url(current - 1) : null,
        next_page_url: current < last ? url(current + 1) : null,
    };
}

describe('Pagination', () => {
    afterEach(cleanup);
    void setLocale('en');

    it('links numbered pages', () => {
        render(<Pagination paginator={page(3, 6)} />);
        expect(screen.getByRole('link', { name: '6' }).getAttribute('href')).toBe('/users?page=6');
        expect(screen.queryByText(/Only the first/)).toBeNull();
    });

    it('hides pages past the offset cap and says why', () => {
        // 150 rows at 15 per page: page 10 is the deepest one the server serves.
        render(<Pagination paginator={page(10, 400)} />);
        expect(screen.queryByRole('link', { name: '400' })).toBeNull();
        expect(screen.queryByRole('link', { name: 'Next' })).toBeNull();
        expect(screen.getByText(/Only the first 10 pages/)).toBeTruthy();
    });

    it('shows only previous and next for cursor pages', () => {
        render(
            <Pagination
                paginator={{
                    data: [],
                    per_page: 20,
                    next_cursor: 'abc',
                    prev_cursor: null,
                    next_page_url: '/operation-logs?cursor=abc',
                    prev_page_url: null,
                }}
            />,
        );
        expect(screen.getByRole('link', { name: 'Next' }).getAttribute('href')).toBe('/operation-logs?cursor=abc');
        expect(screen.queryByText(/total/)).toBeNull();
    });
});
