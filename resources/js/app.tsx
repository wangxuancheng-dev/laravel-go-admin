import '../css/app.css';
import { createInertiaApp, router } from '@inertiajs/react';
import { echo } from '@inertiajs/react/echo';
import { configureEcho } from '@laravel/echo-react';

import AdminLayout from '@/layouts/AdminLayout';
import ErrorLayout from '@/layouts/ErrorLayout';
import { focusFirstError } from '@/lib/form-guards';
import { setRenderedLocale } from '@/lib/i18n';
import '@/lib/theme';
import { setRenderedTimezone } from '@/lib/timezone';
import { toast } from '@/lib/toast';
import { promptForUpdates } from '@/lib/update-prompt';
import type { SharedProps } from '@/types';

router.on('error', focusFirstError);
promptForUpdates();

// Registered before the app boots so the first page's flash is shown too.
router.on('flash', (event) => {
    const { status, error } = event.detail.flash;
    if (status) toast.success(status);
    if (error) toast.error(error);
});

const reverbKey = import.meta.env.VITE_REVERB_APP_KEY;
const live =
    typeof reverbKey === 'string' && reverbKey.length > 0
        ? (() => {
              configureEcho({
                  broadcaster: 'reverb',
                  namespace: false,
              });
              return echo();
          })()
        : undefined;

void createInertiaApp({
    serverHead: true,
    withApp: (app, { page }) => {
        const props = page.props as unknown as SharedProps;
        setRenderedLocale(props.locale);
        setRenderedTimezone(props.user_preferences?.timezone || props.default_timezone);
        return app;
    },
    ...(live ? { live } : {}),
    layout: (name) => {
        if (name.startsWith('admin/') || name.startsWith('platform/')) return AdminLayout;
        if (name === 'Error') return ErrorLayout;
        return undefined;
    },
    progress: {
        color: '#F53003',
    },
});
