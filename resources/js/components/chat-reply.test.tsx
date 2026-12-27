import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { useState } from 'react';
import { afterEach, describe, expect, it, vi } from 'vite-plus/test';

import { ChatReply } from '@/components/chat-reply';

const { post, requestJSON } = vi.hoisted(() => ({ post: vi.fn(), requestJSON: vi.fn() }));
vi.mock('@/lib/http', () => ({ requestJSON }));
vi.mock('@inertiajs/react', () => ({
    usePage: () => ({ props: {} }),
    useForm: (initial: Record<string, unknown>) => {
        const [data, setData] = useState(initial);
        let change = (d: Record<string, unknown>) => d;
        return {
            data,
            setData: (key: string, value: unknown) => setData((d) => ({ ...d, [key]: value })),
            errors: {},
            processing: false,
            reset: vi.fn(),
            transform: (fn: typeof change) => (change = fn),
            post: () => post(change(data)),
        };
    },
}));

describe('ChatReply', () => {
    afterEach(cleanup);

    it('sends a checked translation, but never one the reply has moved on from', async () => {
        requestJSON.mockResolvedValue({ text: 'Right away' });
        render(<ChatReply url="/messages" translate={{ url: '/translations', language: 'en' }} />);
        const box = screen.getByRole('textbox', { name: 'Message' });
        const send = screen.getByRole<HTMLButtonElement>('button', { name: 'Send' });
        fireEvent.change(box, { target: { value: '马上' } });
        fireEvent.click(screen.getByRole('button', { name: 'Translate' }));
        await waitFor(() => expect(screen.getByRole('textbox', { name: 'Translation' })).toBeTruthy());

        fireEvent.change(box, { target: { value: '明天' } });
        expect(send.disabled).toBe(true);
        fireEvent.keyDown(box, { key: 'Enter' });
        expect(post).not.toHaveBeenCalled();

        fireEvent.change(box, { target: { value: '马上' } });
        fireEvent.change(screen.getByRole('textbox', { name: 'Translation' }), { target: { value: 'On it' } });
        fireEvent.click(send);
        expect(post).toHaveBeenCalledWith(
            expect.objectContaining({ body: '马上', translation: 'On it', language: 'en' }),
        );
    });
});
