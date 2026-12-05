import { Head, Link, usePage } from '@inertiajs/react';

import { Button } from '@/components/ui/button';
import { useT } from '@/lib/i18n';
import { cn } from '@/lib/utils';
import type { SharedProps } from '@/types';

interface Props {
    error: {
        status: number;
        message: string;
    };
}

const titles: Record<number, string> = {
    403: "You don't have permission to open this page.",
    404: "This page doesn't exist.",
    419: 'Your session expired. Please refresh and try again.',
    429: 'Too many requests. Please wait a moment.',
    503: 'This workspace is unavailable right now.',
};

export default function Error({ error }: Props) {
    const t = useT();
    const { props } = usePage<SharedProps>();
    const inShell = Boolean(props.auth.user);
    const generic = !error.message || error.message === 'Forbidden' || error.message === 'This action is unauthorized.';
    const message = !generic
        ? error.message
        : (titles[error.status] ?? (error.status >= 500 ? 'Something went wrong on our side.' : error.message));
    const homeItem = props.menus.find((item) => !item.account && item.href.endsWith('/dashboard'));
    const homeHref =
        homeItem?.href ??
        (props.auth.user ? (props.console === 'platform' ? '/platform/dashboard' : '/dashboard') : '/');
    const homeLabel = props.auth.user ? t('Back to dashboard') : t('Back to home');

    return (
        <>
            <Head title={String(error.status)} />
            <div
                className={cn(
                    'flex items-center justify-center px-6',
                    inShell ? 'min-h-[50vh] py-12' : 'min-h-screen bg-zinc-50 dark:bg-zinc-900',
                )}
            >
                <main className="max-w-md space-y-4 text-center">
                    <p className="text-5xl font-semibold tracking-tight text-zinc-900 dark:text-zinc-50">
                        {error.status}
                    </p>
                    <p className="text-zinc-600 dark:text-zinc-400">{t(message)}</p>
                    <Button asChild variant="outline">
                        <Link href={homeHref}>{homeLabel}</Link>
                    </Button>
                </main>
            </div>
        </>
    );
}
