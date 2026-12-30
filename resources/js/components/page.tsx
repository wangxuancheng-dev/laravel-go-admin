import type { PropsWithChildren, ReactNode } from 'react';

import { PageHeader, type Crumb } from '@/components/page-header';
import { PageTitle } from '@/components/page-title';
import { useConsoleTabTitle } from '@/lib/console-tabs';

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
    useConsoleTabTitle(title);

    return (
        <>
            <PageTitle title={title} />
            <PageHeader title={title} actions={actions} breadcrumbs={breadcrumbs} />
            <div className="min-w-0 w-full">{children}</div>
        </>
    );
}
