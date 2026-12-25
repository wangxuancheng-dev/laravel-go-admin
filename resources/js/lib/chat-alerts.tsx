import { useEchoPublic, useEcho } from '@laravel/echo-react';
import { useEffect, useRef, useState } from 'react';

import { requestJSON } from '@/lib/http';

/** Chimes when count goes up, such as a new chat waiting or a new message in one. */
export function useChime(count: number) {
    const last = useRef(count);
    useEffect(() => {
        if (count > last.current) chime();
        last.current = count;
    }, [count]);
}

export const canNotify = () => typeof window !== 'undefined' && 'Notification' in window;

/** How the desk alerts this browser's reader: a chime, and a desktop notice while the page is in the background. */
export type AlertPrefs = { sound: boolean; desktop: boolean };

const alertsKey = 'support.alerts';

function storedAlerts(): AlertPrefs {
    try {
        return { sound: true, desktop: false, ...JSON.parse(window.localStorage.getItem(alertsKey) ?? '{}') };
    } catch {
        return { sound: true, desktop: false };
    }
}

/** The reader's alert choices, kept in this browser. */
export function useAlertPrefs(): [AlertPrefs, (prefs: AlertPrefs) => void] {
    const [prefs, setPrefs] = useState(storedAlerts);
    return [
        prefs,
        (next) => {
            setPrefs(next);
            try {
                window.localStorage.setItem(alertsKey, JSON.stringify(next));
            } catch {
                // Private mode / quota: the choice lasts until the page closes.
            }
        },
    ];
}

/** Alerts each time `latest` (the id of the newest message to hear about) grows, as `prefs` allow. */
export function useMessageAlert(latest: number, prefs: AlertPrefs, title: string, body: string) {
    const last = useRef(latest);
    useEffect(() => {
        if (latest > last.current) {
            if (prefs.sound) chime();
            if (prefs.desktop && document.hidden && canNotify() && Notification.permission === 'granted') {
                const notice = new Notification(title, { body, tag: 'support-desk' });
                notice.onclick = () => {
                    window.focus();
                    notice.close();
                };
            }
        }
        last.current = latest;
    }, [latest, prefs, title, body]);
}

function chime() {
    try {
        const audio = new AudioContext();
        const tone = audio.createOscillator();
        const gain = audio.createGain();
        tone.frequency.value = 880;
        gain.gain.setValueAtTime(0.15, audio.currentTime);
        gain.gain.exponentialRampToValueAtTime(0.001, audio.currentTime + 0.4);
        tone.connect(gain).connect(audio.destination);
        tone.start();
        tone.stop(audio.currentTime + 0.4);
        tone.onended = () => void audio.close();
    } catch {
        // Browsers refuse sound before the page has been clicked; the title count still shows.
    }
}

/**
 * How many of the other side's messages arrived while the page was in the background; 0 again once it is
 * looked at. `latest` is the id of the newest message from the other side.
 */
export function useUnseen(latest: number | undefined) {
    const [unseen, setUnseen] = useState(0);
    const seen = useRef(latest);

    useEffect(() => {
        if (latest === undefined || latest === seen.current) return;
        if (document.hidden) setUnseen((n) => n + 1);
        else seen.current = latest;
    }, [latest]);

    useEffect(() => {
        const look = () => {
            if (document.hidden) return;
            seen.current = latest;
            setUnseen(0);
        };
        document.addEventListener('visibilitychange', look);
        return () => document.removeEventListener('visibilitychange', look);
    }, [latest]);

    return unseen;
}

const typingFor = 4000;

/** A function to call as the reader types: it tells url at most every few seconds. */
export function useSendTyping(url: string) {
    const last = useRef(0);
    return () => {
        const now = Date.now();
        if (now - last.current < typingFor - 1000) return;
        last.current = now;
        void requestJSON(url, { method: 'POST' }).catch(() => undefined);
    };
}

type Typing = { conversation_id: number; from: string };

/** Listens for the other side typing in chat `id` on a public channel (the visitor's) or a private one (the desk's). */
export function TypingListener({
    channel,
    visibility,
    id,
    from,
    onTyping,
}: {
    channel: string;
    visibility: 'public' | 'private';
    id: number;
    from: string;
    onTyping: (typing: boolean) => void;
}) {
    const timer = useRef<ReturnType<typeof setTimeout>>(undefined);
    const heard = (event: Typing) => {
        if (event.conversation_id !== id || event.from !== from) return;
        onTyping(true);
        clearTimeout(timer.current);
        timer.current = setTimeout(() => onTyping(false), typingFor);
    };
    useEffect(() => () => clearTimeout(timer.current), []);
    return visibility === 'public' ? (
        <PublicListener channel={channel} onEvent={heard} />
    ) : (
        <PrivateListener channel={channel} onEvent={heard} />
    );
}

function PublicListener({ channel, onEvent }: { channel: string; onEvent: (event: Typing) => void }) {
    useEchoPublic<Typing>(channel, '.support-chat.typing', onEvent);
    return null;
}

function PrivateListener({ channel, onEvent }: { channel: string; onEvent: (event: Typing) => void }) {
    useEcho<Typing>(channel, '.support-chat.typing', onEvent);
    return null;
}
