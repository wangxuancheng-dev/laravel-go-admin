import { describe, expect, it } from 'vite-plus/test';

import { detailsOf, historyKey, type HistoryEntry } from '@/components/activity-history';

const entry = (patch: Partial<HistoryEntry>): HistoryEntry => ({
    id: 1,
    method: 'PUT',
    action: '',
    actor: null,
    created_at: '2026-12-13T00:00:00Z',
    ...patch,
});

describe('historyKey', () => {
    it('names an operation by method and sub-path, with ids generalised', () => {
        expect(historyKey(entry({ method: 'PUT', action: '' }))).toBe('PUT ');
        expect(historyKey(entry({ method: 'DELETE', action: '/invites/42' }))).toBe('DELETE /invites/{id}');
        expect(historyKey(entry({ method: 'POST', action: '/domains/7/verify' }))).toBe('POST /domains/{id}/verify');
    });
});

describe('detailsOf', () => {
    it('lists only the fields a recorded diff changed', () => {
        const details = detailsOf(entry({ before: { name: 'Ada', plan: 'pro' }, after: { name: 'Bea', plan: 'pro' } }));
        expect(details).toEqual([['name', 'Ada → Bea']]);
    });

    it('writes lists as plain values and an empty one as a dash', () => {
        const details = detailsOf(
            entry({ before: { roles: ['Admin'], tags: [] }, after: { roles: ['Admin', 'Editor'], tags: ['vip'] } }),
        );
        expect(details).toEqual([
            ['roles', 'Admin → Admin, Editor'],
            ['tags', '— → vip'],
        ]);
    });

    it('falls back to the submitted form, without tokens or passwords', () => {
        const details = detailsOf(
            entry({ input: { _token: 'x', name: 'Bea', password: '[redacted]', role_ids: [1, 2] } }),
        );
        expect(details).toEqual([
            ['name', 'Bea'],
            ['role_ids', '1, 2'],
        ]);
    });
});
