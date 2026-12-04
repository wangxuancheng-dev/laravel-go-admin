import { Link, usePage } from '@inertiajs/react';
import type { ReactNode } from 'react';

import {
    Breadcrumb,
    BreadcrumbItem,
    BreadcrumbLink,
    BreadcrumbList,
    BreadcrumbPage,
    BreadcrumbSeparator,
} from '@/components/ui/breadcrumb';
import { useT } from '@/lib/i18n';
import type { SharedProps } from '@/types';

export type Crumb = { label: string; href?: string };

export function PageHeader({
    title,
    actions,
    breadcrumbs,
}: {
    title: string;
    actions?: ReactNode;
    breadcrumbs?: Crumb[];
}) {
    const t = useT();
    const { props, url } = usePage<SharedProps>();
    const path = url.split('?')[0];
    const home = props.console === 'platform' ? '/platform' : '/';
    const current = props.menus.find((item) => path === item.href || path.startsWith(`${item.href}/`));
    const crumbs =
        breadcrumbs ??
        ([
            { label: props.console === 'platform' ? t('Platform') : t('Admin'), href: home },
            current && current.href !== home ? { label: t(current.title), href: current.href } : null,
            current?.href !== path && path !== home ? { label: title } : null,
        ].filter(Boolean) as Crumb[]);

    // Drop a trailing crumb that repeats the page title; hide a lone home crumb.
    const trail = crumbs.filter((crumb, index) => !(index === crumbs.length - 1 && crumb.label === title));
    const showTrail = trail.length > 1;

    return (
        <header className="space-y-3 rounded-2xl border border-zinc-200 bg-white px-6 py-4">
            {showTrail ? (
                <Breadcrumb>
                    <BreadcrumbList>
                        {trail.map((crumb, index) => (
                            <div key={`${crumb.label}-${index}`} className="contents">
                                {index > 0 ? <BreadcrumbSeparator /> : null}
                                <BreadcrumbItem>
                                    {crumb.href && index < trail.length - 1 ? (
                                        <BreadcrumbLink asChild>
                                            <Link href={crumb.href}>{crumb.label}</Link>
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
                <h1 className="text-xl font-semibold tracking-tight">{title}</h1>
                {actions}
            </div>
        </header>
    );
}
