import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeAll, describe, expect, it, vi } from 'vite-plus/test';

import { ChatThread, type ChatMessage } from '@/components/chat-thread';
import { ConfirmProvider } from '@/components/confirm-dialog';

const post = vi.hoisted(() => vi.fn());
vi.mock('@inertiajs/react', () => ({
    router: { delete: vi.fn(), post },
    useForm: vi.fn(),
    usePage: () => ({ props: {} }),
}));

const message: ChatMessage = {
    id: 1,
    sender: 'agent',
    body: 'Hello',
    translation: '',
    attachment_name: null,
    attachment_type: null,
    created_at: new Date().toISOString(),
};

function thread(changes: Partial<ChatMessage>) {
    render(
        <ConfirmProvider>
            <ChatThread
                messages={[{ ...message, ...changes }]}
                hasOlder={false}
                historyUrl="/messages"
                mine="agent"
                fileUrl={(id) => `/files/${id}`}
                recallUrl={() => '/messages/1'}
                recallMinutes={2}
                editUrl={() => '/messages/1'}
                editMinutes={2}
                hideUrl={() => '/messages/1/hides'}
                onQuote={() => {}}
            />
        </ConfirmProvider>,
    );
}

describe('ChatThread', () => {
    beforeAll(() => {
        vi.stubGlobal(
            'ResizeObserver',
            class {
                observe() {}
                unobserve() {}
                disconnect() {}
            },
        );
    });
    afterEach(cleanup);

    it('lists what can be done with a message under More, with quoting beside it', () => {
        thread({});
        expect(screen.getByRole('button', { name: 'Quote' })).toBeTruthy();
        expect(screen.queryByRole('button', { name: 'Recall' })).toBeNull();
        expect(screen.queryByRole('button', { name: 'View full text' })).toBeNull();

        fireEvent.keyDown(screen.getByRole('button', { name: 'More' }), { key: 'Enter' });
        expect(screen.getAllByRole('menuitem').map((item) => item.textContent)).toEqual([
            'Copy text',
            'Recall',
            'Edit',
            'Delete',
            'Info',
        ]);
        fireEvent.click(screen.getByRole('menuitem', { name: 'Info' }));
        expect(within(screen.getByRole('dialog')).getByText('Hello')).toBeTruthy();
    });

    it('drops a message the reader deleted for themselves', async () => {
        thread({});
        fireEvent.keyDown(screen.getByRole('button', { name: 'More' }), { key: 'Enter' });
        fireEvent.click(screen.getByRole('menuitem', { name: 'Delete' }));
        expect(post).not.toHaveBeenCalled();
        fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Delete' }));
        await waitFor(() => expect(post).toHaveBeenCalled());
        const [url, , options] = post.mock.calls[0];
        expect(url).toBe('/messages/1/hides');
        expect(screen.getByText('Hello')).toBeTruthy();
        act(() => void options.onSuccess());
        expect(screen.queryByText('Hello')).toBeNull();
    });

    it('folds a long message and opens its full text', () => {
        const body = 'long '.repeat(100) + 'end';
        thread({ body });
        fireEvent.click(screen.getByRole('button', { name: 'View full text' }));
        expect(within(screen.getByRole('dialog')).getByText(body)).toBeTruthy();
    });

    it('offers to download an image', () => {
        thread({ body: '', attachment_name: 'cat.png', attachment_type: 'image/png' });
        fireEvent.click(screen.getByRole('button', { name: 'Preview' }));
        const link = screen.getByRole('link', { name: 'Download' });
        expect(link.getAttribute('href')).toBe('/files/1');
        expect(link.getAttribute('download')).toBe('cat.png');
    });
});
