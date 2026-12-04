import { Link, router, usePage } from '@inertiajs/react';
import {
    Bell,
    BookMarked,
    Building2,
    Cable,
    ChartColumn,
    CreditCard,
    Download,
    FileText,
    Image,
    KeyRound,
    Layers,
    LayoutDashboard,
    ListTodo,
    LogOut,
    ScrollText,
    Settings,
    Shield,
    ShieldAlert,
    ShieldCheck,
    TriangleAlert,
    Upload,
    UserRound,
    Users,
    Webhook,
    type LucideIcon,
} from 'lucide-react';
import type { PropsWithChildren } from 'react';

import { ConfirmProvider } from '@/components/confirm-dialog';
import { LocaleSwitcher } from '@/components/locale-switcher';
import { NotificationBell } from '@/components/notification-bell';
import { TimezoneSwitcher } from '@/components/timezone-switcher';
import { Toaster } from '@/components/toaster';
import { Button } from '@/components/ui/button';
import { useT } from '@/lib/i18n';
import { cn } from '@/lib/utils';
import type { MenuItem, SharedProps } from '@/types';

const icons: Record<string, LucideIcon> = {
    Bell,
    BookMarked,
    Building2,
    Cable,
    ChartColumn,
    CreditCard,
    Download,
    FileText,
    Image,
    KeyRound,
    Layers,
    LayoutDashboard,
    ListTodo,
    ScrollText,
    Settings,
    Shield,
    ShieldAlert,
    ShieldCheck,
    TriangleAlert,
    Upload,
    UserRound,
    Users,
    Webhook,
};

/**
 * Shell for both consoles, kept mounted across visits (see app.tsx); the
 * server sends only the menu items the user may open.
 */
export default function AdminLayout({ children }: PropsWithChildren) {
    const { props, url } = usePage<SharedProps>();
    const t = useT();
    const path = url.split('?')[0];
    const isActive = (item: MenuItem) => path === item.href || path.startsWith(`${item.href}/`);
    const consoleName = props.console === 'platform' ? t('Platform') : t('Admin');

    const impersonating = props.impersonating;

    return (
        <ConfirmProvider>
            <Toaster />
            <div className="min-h-screen bg-zinc-50 text-zinc-900">
                {impersonating ? (
                    <div className="border-b border-amber-200 bg-amber-50 px-4 py-2 text-sm text-amber-950">
                        <div className="mx-auto flex max-w-7xl flex-wrap items-center justify-between gap-2 lg:px-8">
                            <p>
                                {t('Viewing as {email}', { email: impersonating.email })}
                                {impersonating.tenant ? (
                                    <span className="text-amber-800">
                                        {' '}
                                        ({t('tenant')} {impersonating.tenant})
                                    </span>
                                ) : null}
                            </p>
                            <Button
                                size="sm"
                                variant="outline"
                                className="border-amber-300 bg-white"
                                onClick={() => router.post('/impersonation/leave')}
                            >
                                {t('Exit impersonation')}
                            </Button>
                        </div>
                    </div>
                ) : null}
                <header className="sticky top-0 z-40 border-b border-zinc-200 bg-white lg:hidden">
                    <div className="flex items-center justify-between px-4 py-3">
                        <div>
                            <div className="text-[10px] font-medium tracking-[0.2em] text-zinc-400 uppercase">
                                {consoleName}
                            </div>
                            <div className="font-semibold">{props.name}</div>
                        </div>
                        <div className="flex items-center gap-1">
                            <NotificationBell />
                            <TimezoneSwitcher />
                            <LocaleSwitcher />
                            <Button variant="ghost" size="sm" onClick={() => router.post('/logout')}>
                                <LogOut className="h-4 w-4" />
                                <span className="sr-only">{t('Log out')}</span>
                            </Button>
                        </div>
                    </div>
                    <nav className="flex gap-1 overflow-x-auto px-4 pb-3">
                        {props.menus.map((item) => (
                            <Link
                                key={item.href}
                                href={item.href}
                                className={cn(
                                    'shrink-0 rounded-full px-3 py-1.5 text-sm',
                                    isActive(item) ? 'bg-zinc-900 text-white' : 'bg-zinc-100 text-zinc-600',
                                )}
                            >
                                {t(item.title)}
                            </Link>
                        ))}
                    </nav>
                </header>

                <div className="mx-auto flex min-h-screen max-w-7xl gap-6 px-4 py-6 lg:px-8">
                    <aside className="sticky top-6 hidden h-[calc(100vh-3rem)] w-60 shrink-0 flex-col rounded-2xl border border-zinc-200 bg-white p-4 lg:flex">
                        <div className="mb-6 px-2">
                            <div className="text-xs font-medium tracking-[0.2em] text-zinc-400 uppercase">
                                {consoleName}
                            </div>
                            <div className="mt-1 text-lg font-semibold">{props.name}</div>
                        </div>
                        <nav className="flex flex-1 flex-col gap-1 overflow-y-auto">
                            {props.menus.map((item) => {
                                const Icon = icons[item.icon];
                                return (
                                    <Link
                                        key={item.href}
                                        href={item.href}
                                        aria-current={isActive(item) ? 'page' : undefined}
                                        className={cn(
                                            'flex items-center gap-2 rounded-lg px-3 py-2 text-sm transition-colors',
                                            isActive(item)
                                                ? 'bg-zinc-900 text-white'
                                                : 'text-zinc-600 hover:bg-zinc-100',
                                        )}
                                    >
                                        {Icon && <Icon aria-hidden="true" className="h-4 w-4" />}
                                        {t(item.title)}
                                    </Link>
                                );
                            })}
                        </nav>
                        <div className="mt-4 border-t border-zinc-100 pt-4">
                            <div className="flex items-center gap-2 px-2">
                                {props.auth.user?.avatar_url ? (
                                    <img
                                        src={props.auth.user.avatar_url}
                                        alt=""
                                        className="h-8 w-8 rounded-full object-cover ring-1 ring-zinc-200"
                                    />
                                ) : null}
                                <div className="min-w-0">
                                    <div className="truncate text-sm font-medium">{props.auth.user?.name}</div>
                                    <div className="truncate text-xs text-zinc-500">{props.auth.user?.email}</div>
                                </div>
                            </div>
                            <div className="mt-2 flex flex-wrap items-center justify-between gap-1">
                                <Button variant="ghost" size="sm" onClick={() => router.post('/logout')}>
                                    <LogOut className="h-4 w-4" />
                                    {t('Log out')}
                                </Button>
                                <div className="flex items-center">
                                    <NotificationBell />
                                    <TimezoneSwitcher />
                                    <LocaleSwitcher />
                                </div>
                            </div>
                        </div>
                    </aside>

                    <main className="flex min-w-0 flex-1 flex-col gap-6">{children}</main>
                </div>
            </div>
        </ConfirmProvider>
    );
}
