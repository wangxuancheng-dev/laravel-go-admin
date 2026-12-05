import { usePage } from '@inertiajs/react';
import type { PropsWithChildren } from 'react';

import AdminLayout from '@/layouts/AdminLayout';
import type { SharedProps } from '@/types';

/** Keep 403/404/419 inside the console shell when signed in; guests stay full-page. */
export default function ErrorLayout({ children }: PropsWithChildren) {
    const { props } = usePage<SharedProps>();
    if (props.auth.user) {
        return <AdminLayout>{children}</AdminLayout>;
    }
    return children;
}
