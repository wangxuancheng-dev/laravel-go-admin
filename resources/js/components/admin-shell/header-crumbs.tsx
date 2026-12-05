import { Link, usePage } from '@inertiajs/react';

import {
    Breadcrumb,
    BreadcrumbItem,
    BreadcrumbLink,
    BreadcrumbList,
    BreadcrumbPage,
    BreadcrumbSeparator,
} from '@/components/ui/breadcrumb';
import { buildCrumbs } from '@/lib/crumbs';
import { useT } from '@/lib/i18n';
import type { SharedProps } from '@/types';

export function HeaderCrumbs() {
    const t = useT();
    const { props, url } = usePage<SharedProps>();
    const path = url.split('?')[0];
    const homeHref = props.console === 'platform' ? '/platform/dashboard' : '/dashboard';
    const consoleLabel = props.console === 'platform' ? t('Platform') : t('Admin');
    const trail = buildCrumbs({
        path,
        menus: props.menus,
        consoleLabel,
        homeHref,
        translate: t,
    });
    const visible = trail.length > 0 ? trail : [{ label: consoleLabel, href: homeHref }];

    return (
        <Breadcrumb className="min-w-0">
            <BreadcrumbList className="flex-nowrap overflow-x-auto text-xs sm:text-sm">
                {visible.map((crumb, index) => (
                    <div key={`${crumb.label}-${index}`} className="contents">
                        {index > 0 ? <BreadcrumbSeparator /> : null}
                        <BreadcrumbItem className="shrink-0">
                            {crumb.href && index < visible.length - 1 ? (
                                <BreadcrumbLink asChild>
                                    <Link href={crumb.href} prefetch>
                                        {crumb.label}
                                    </Link>
                                </BreadcrumbLink>
                            ) : (
                                <BreadcrumbPage className="truncate font-medium">{crumb.label}</BreadcrumbPage>
                            )}
                        </BreadcrumbItem>
                    </div>
                ))}
            </BreadcrumbList>
        </Breadcrumb>
    );
}
