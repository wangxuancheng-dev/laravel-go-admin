import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test';

import { STREAM_RETRY_MS, subscribeUnreadStream } from '@/components/notification-bell';

class FakeEventSource {
    static readonly CONNECTING = 0;
    static readonly OPEN = 1;
    static readonly CLOSED = 2;
    static opened: FakeEventSource[] = [];

    readyState = FakeEventSource.CONNECTING;
    private listeners: Record<string, ((event: unknown) => void)[]> = {};

    constructor(readonly url: string) {
        FakeEventSource.opened.push(this);
    }

    addEventListener(type: string, listener: (event: unknown) => void) {
        (this.listeners[type] ??= []).push(listener);
    }

    close() {
        this.readyState = FakeEventSource.CLOSED;
    }

    emit(type: string, event: unknown = {}) {
        this.listeners[type]?.forEach((listener) => listener(event));
    }
}

describe('subscribeUnreadStream', () => {
    beforeEach(() => {
        vi.useFakeTimers();
        FakeEventSource.opened = [];
        vi.stubGlobal('EventSource', FakeEventSource);
    });

    afterEach(() => {
        vi.useRealTimers();
        vi.unstubAllGlobals();
    });

    it('opens the stream again after the server refuses it', () => {
        const counts: number[] = [];
        const unsubscribe = subscribeUnreadStream('/platform', (count) => counts.push(count));
        const refused = FakeEventSource.opened[0];

        refused.readyState = FakeEventSource.CLOSED;
        refused.emit('error');
        vi.advanceTimersByTime(STREAM_RETRY_MS);

        expect(FakeEventSource.opened).toHaveLength(2);
        const retried = FakeEventSource.opened[1];
        expect(retried.url).toBe('/platform/notifications/stream');
        retried.emit('unread', { data: JSON.stringify({ count: 3 }) });
        expect(counts).toEqual([3]);
        unsubscribe();
    });

    it("leaves a dropped connection to the browser's own retry", () => {
        const unsubscribe = subscribeUnreadStream('', () => {});

        FakeEventSource.opened[0].emit('error');
        vi.advanceTimersByTime(STREAM_RETRY_MS);

        expect(FakeEventSource.opened).toHaveLength(1);
        unsubscribe();
    });

    it('stops retrying once nothing listens', () => {
        const unsubscribe = subscribeUnreadStream('', () => {});
        const refused = FakeEventSource.opened[0];

        refused.readyState = FakeEventSource.CLOSED;
        refused.emit('error');
        unsubscribe();
        vi.advanceTimersByTime(STREAM_RETRY_MS);

        expect(FakeEventSource.opened).toHaveLength(1);
    });
});
