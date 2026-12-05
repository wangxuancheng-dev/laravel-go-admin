import { Head } from '@inertiajs/react';
import type { PropsWithChildren, ReactNode } from 'react';

import { PageHeader, type Crumb } from '@/components/page-header';

/** A console page's title, header actions and content, inside the persistent AdminLayout. */
export function Page({
    title,
    actions,
    breadcrumbs,
    children,
}: PropsWithChildren<{
    title: string;
    actions?: ReactNode;
    breadcrumbs?: Crumb[];
}>) {
    return (
        <>
            <Head title={title} />
            <PageHeader title={title} actions={actions} breadcrumbs={breadcrumbs} />
            <div className="min-w-0 w-full">{children}</div>
        </>
    );
}
