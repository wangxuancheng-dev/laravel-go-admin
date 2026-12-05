import { Link } from '@inertiajs/react';
import type { ReactNode } from 'react';

import {
    Breadcrumb,
    BreadcrumbItem,
    BreadcrumbLink,
    BreadcrumbList,
    BreadcrumbPage,
    BreadcrumbSeparator,
} from '@/components/ui/breadcrumb';
import type { Crumb } from '@/lib/crumbs';

export type { Crumb };

/** Page title and actions. Shell header already shows the default trail; pass breadcrumbs only for custom trails. */
export function PageHeader({
    title,
    actions,
    breadcrumbs,
}: {
    title: string;
    actions?: ReactNode;
    breadcrumbs?: Crumb[];
}) {
    const showTrail = Boolean(breadcrumbs && breadcrumbs.length > 1);

    return (
        <header className="space-y-1">
            {showTrail && breadcrumbs ? (
                <Breadcrumb>
                    <BreadcrumbList className="flex-nowrap overflow-x-auto">
                        {breadcrumbs.map((crumb, index) => (
                            <div key={`${crumb.label}-${index}`} className="contents">
                                {index > 0 ? <BreadcrumbSeparator /> : null}
                                <BreadcrumbItem className="shrink-0">
                                    {crumb.href && index < breadcrumbs.length - 1 ? (
                                        <BreadcrumbLink asChild>
                                            <Link href={crumb.href} prefetch>
                                                {crumb.label}
                                            </Link>
                                        </BreadcrumbLink>
                                    ) : (
                                        <BreadcrumbPage>{crumb.label}</BreadcrumbPage>
                                    )}
                                </BreadcrumbItem>
                            </div>
                        ))}
                    </BreadcrumbList>
                </Breadcrumb>
            ) : null}
            <div className="flex flex-wrap items-center justify-between gap-3">
                <h1
                    id="console-page-title"
                    tabIndex={-1}
                    className="min-w-0 text-2xl font-bold tracking-tight outline-none"
                >
                    {title}
                </h1>
                {actions ? (
                    <div className="flex w-full flex-wrap items-center gap-2 sm:ml-auto sm:w-auto sm:justify-end">
                        {actions}
                    </div>
                ) : null}
            </div>
        </header>
    );
}
