import '../css/app.css';
import { createInertiaApp, router } from '@inertiajs/react';

import AdminLayout from '@/layouts/AdminLayout';
import ErrorLayout from '@/layouts/ErrorLayout';
import { focusFirstError } from '@/lib/form-guards';
import '@/lib/theme';
import { toast } from '@/lib/toast';

router.on('error', focusFirstError);

// Registered before the app boots so the first page's flash is shown too.
router.on('flash', (event) => {
    const { status, error } = event.detail.flash;
    if (status) toast.success(status);
    if (error) toast.error(error);
});

void createInertiaApp({
    serverHead: true,
    layout: (name) => {
        if (name.startsWith('admin/') || name.startsWith('platform/')) return AdminLayout;
        if (name === 'Error') return ErrorLayout;
        return undefined;
    },
    progress: {
        color: '#F53003',
    },
});
