import { Head, usePage } from '@inertiajs/react';

import type { SharedProps } from '@/types';

/** The browser tab's title: the page's, then the workspace's name. */
export function PageTitle({ title }: { title: string }) {
    const { name } = usePage<SharedProps>().props;
    return <Head title={`${title} · ${name}`} />;
}
