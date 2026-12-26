import { usePage } from '@inertiajs/react';
import { useEffect, type PropsWithChildren, type ReactNode } from 'react';

import { PageHeader, type Crumb } from '@/components/page-header';
import { PageTitle } from '@/components/page-title';
import { matchMenu, touchConsoleTab } from '@/lib/console-tabs';
import { englishOf } from '@/lib/i18n';
import type { SharedProps } from '@/types';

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
    const { url, props } = usePage<SharedProps>();

    useEffect(() => {
        if (!title || !props.console || !props.menus) return;
        if (matchMenu(url, props.menus)) return;
        touchConsoleTab(props.console, url, englishOf(title));
    }, [props.console, props.menus, title, url]);

    return (
        <>
            <PageTitle title={title} />
            <PageHeader title={title} actions={actions} breadcrumbs={breadcrumbs} />
            <div className="min-w-0 w-full">{children}</div>
        </>
    );
}
