import { Head, Link } from '@inertiajs/react';

import { Button } from '@/components/ui/button';
import { useT } from '@/lib/i18n';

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
    const generic = !error.message || error.message === 'Forbidden' || error.message === 'This action is unauthorized.';
    const message = !generic
        ? error.message
        : (titles[error.status] ?? (error.status >= 500 ? 'Something went wrong on our side.' : error.message));

    return (
        <>
            <Head title={String(error.status)} />
            <div className="flex min-h-screen items-center justify-center bg-zinc-50 dark:bg-zinc-900 px-6">
                <main className="max-w-md space-y-4 text-center">
                    <p className="text-5xl font-semibold tracking-tight text-zinc-900 dark:text-zinc-50">
                        {error.status}
                    </p>
                    <p className="text-zinc-600 dark:text-zinc-400">{t(message)}</p>
                    <Button asChild variant="outline">
                        <Link href="/">{t('Back to home')}</Link>
                    </Button>
                </main>
            </div>
        </>
    );
}
