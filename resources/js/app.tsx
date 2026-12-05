import '../css/app.css';
import { createInertiaApp, router } from '@inertiajs/react';

import AdminLayout from '@/layouts/AdminLayout';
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
    layout: (name) => (name.startsWith('admin/') || name.startsWith('platform/') ? AdminLayout : undefined),
    progress: {
        color: '#F53003',
    },
});
