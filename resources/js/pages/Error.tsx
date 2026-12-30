import { Link, router, usePage } from '@inertiajs/react';
import { useEffect, useState } from 'react';

import { PageTitle } from '@/components/page-title';
import { Button } from '@/components/ui/button';
import { useConsoleTabTitle } from '@/lib/console-tabs';
import { useT } from '@/lib/i18n';
import { toast } from '@/lib/toast';
import { cn } from '@/lib/utils';
import type { SharedProps } from '@/types';

interface Props {
    error: {
        status: number;
        message: string;
    };
}

// What the server says when the code gave no reason of its own.
const genericMessages = [
    'Forbidden',
    'This action is unauthorized.',
    'Not Found',
    'Page Expired',
    'Too Many Requests',
    'Service Unavailable',
    'Internal Server Error',
    'Server Error',
];

const titles: Record<number, string> = {
    403: "You don't have permission to open this page.",
    404: "This page doesn't exist.",
    419: 'Your session expired. Please refresh and try again.',
    429: 'Too many requests. Please wait a moment.',
    503: 'This workspace is unavailable right now.',
};

export default function Error({ error }: Props) {
    const t = useT();
    const { props, url } = usePage<SharedProps>();
    const inShell = Boolean(props.auth.user);
    useConsoleTabTitle(inShell ? String(error.status) : '');
    const [copying, setCopying] = useState(false);
    const generic = !error.message || genericMessages.includes(error.message);
    const message = !generic
        ? error.message
        : (titles[error.status] ?? (error.status >= 500 ? 'Something went wrong on our side.' : error.message));
    const homeItem = props.menus.find((item) => !item.account && item.href.endsWith('/dashboard'));
    const homeHref = homeItem?.href ?? (props.auth.user ? `${props.base}/dashboard` : '/');
    const homeLabel = props.auth.user ? t('Back to dashboard') : t('Back to home');
    const canRetry = error.status === 419 || error.status >= 500;

    useEffect(() => {
        if (inShell) return;
        document.getElementById('console-page-title')?.focus({ preventScroll: true });
    }, [inShell, url]);

    async function copyDetails() {
        const details = [
            `HTTP ${error.status}`,
            t(message),
            typeof window !== 'undefined' ? window.location.href : url,
        ].join('\n');
        setCopying(true);
        try {
            await navigator.clipboard.writeText(details);
            toast.success(t('Copied to clipboard.'));
        } catch {
            toast.error(t('Could not copy. Select the text and copy it manually.'));
        } finally {
            setCopying(false);
        }
    }

    return (
        <>
            <PageTitle title={String(error.status)} />
            <div
                className={cn(
                    'flex items-center justify-center px-6',
                    inShell ? 'min-h-[50vh] py-12' : 'min-h-screen bg-zinc-50 dark:bg-zinc-900',
                )}
            >
                <main className="max-w-md space-y-4 text-center">
                    <p
                        id="console-page-title"
                        tabIndex={-1}
                        className="text-5xl font-semibold tracking-tight text-zinc-900 outline-none dark:text-zinc-50"
                    >
                        {error.status}
                    </p>
                    <p className="text-zinc-600 dark:text-zinc-400">{t(message)}</p>
                    <div className="flex flex-wrap items-center justify-center gap-2">
                        {canRetry ? (
                            <Button type="button" onClick={() => router.reload()}>
                                {t('Retry')}
                            </Button>
                        ) : null}
                        <Button asChild variant="outline">
                            <Link href={homeHref}>{homeLabel}</Link>
                        </Button>
                        <Button type="button" variant="ghost" disabled={copying} onClick={copyDetails}>
                            {t('Copy details')}
                        </Button>
                    </div>
                </main>
            </div>
        </>
    );
}
