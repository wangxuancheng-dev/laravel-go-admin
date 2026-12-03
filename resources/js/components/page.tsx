import { Head } from '@inertiajs/react';
import type { PropsWithChildren, ReactNode } from 'react';

import { FlashStatus } from '@/components/flash-status';
import { PageHeader } from '@/components/page-header';

/** A console page's title, header actions and content, inside the persistent AdminLayout. */
export function Page({ title, actions, children }: PropsWithChildren<{ title: string; actions?: ReactNode }>) {
    return (
        <>
            <Head title={title} />
            <PageHeader title={title} actions={actions} />
            <FlashStatus />
            <div className="min-w-0 flex-1">{children}</div>
        </>
    );
}
