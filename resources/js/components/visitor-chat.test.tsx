import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vite-plus/test';

import type { VisitorConversation } from '@/components/visitor-chat';
import Support from '@/pages/public/Support';

const page = vi.hoisted(() => ({ url: '/support', props: { name: 'Acme', flash: {} } }));

vi.mock('@inertiajs/react', async (original) => ({
    ...(await original<typeof import('@inertiajs/react')>()),
    Head: () => null,
    usePage: () => page,
}));

vi.stubGlobal(
    'ResizeObserver',
    class {
        observe() {}
        unobserve() {}
        disconnect() {}
    },
);

afterEach(cleanup);

const chat = (status: string): VisitorConversation => ({
    id: 1,
    status,
    rating: null,
    agent_read_at: null,
    queue_position: 0,
    has_older: false,
    recall_minutes: 0,
    edit_minutes: 0,
    messages: [],
});

function boxFor(url: string, conversation: VisitorConversation | null) {
    page.url = url;
    render(<Support open conversation={conversation} />);
    return screen.queryAllByRole<HTMLTextAreaElement>('textbox').find((el) => el.tagName === 'TEXTAREA');
}

describe('Support opened from an order', () => {
    it.each([
        ['with no chat', null],
        ['in the open chat', chat('open')],
        ['in a new chat after the last one ended', chat('closed')],
    ])('names the order %s', (_, conversation) => {
        expect(boxFor('/support?order=A-100', conversation)?.value).toBe('Order number: A-100\n');
    });

    it('leaves the box empty without an order, or with something that is not an order number', () => {
        expect(boxFor('/support', null)?.value).toBe('');
        cleanup();
        expect(boxFor('/support?order=call%20me%20now', null)?.value).toBe('');
    });
});
