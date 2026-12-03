import '../css/app.css';
import { createInertiaApp } from '@inertiajs/react';

import AdminLayout from '@/layouts/AdminLayout';

void createInertiaApp({
    serverHead: true,
    layout: (name) => (name.startsWith('admin/') || name.startsWith('platform/') ? AdminLayout : undefined),
    progress: {
        color: '#F53003',
    },
});
