import { router, usePage } from '@inertiajs/react';
import { Menu, PanelLeft } from 'lucide-react';
import { useEffect, useState, type PropsWithChildren } from 'react';

import { Brand } from '@/components/admin-shell/brand';
import { HeaderCrumbs } from '@/components/admin-shell/header-crumbs';
import { HeaderTools } from '@/components/admin-shell/header-tools';
import { NavLinks } from '@/components/admin-shell/nav';
import { NavUser } from '@/components/admin-shell/nav-user';
import { CommandPalette } from '@/components/command-palette';
import { ConfirmProvider } from '@/components/confirm-dialog';
import { ConsoleTabs } from '@/components/console-tabs';
import { SignInAgain } from '@/components/sign-in-again';
import { Toaster } from '@/components/toaster';
import { Button } from '@/components/ui/button';
import { Separator } from '@/components/ui/separator';
import { Sheet, SheetContent, SheetTitle, SheetTrigger } from '@/components/ui/sheet';
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '@/components/ui/tooltip';
import { useT } from '@/lib/i18n';
import { setSidebarCollapsed, useSidebarCollapsed } from '@/lib/sidebar-collapsed';
import { applyBrandColor } from '@/lib/brand';
import { getTheme, isTheme, setTheme } from '@/lib/theme';
import { adoptWorkspaceTimezone, getTimezone, isTimezone, setTimezone } from '@/lib/timezone';
import { cn } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';
import type { SharedProps } from '@/types';

/**
 * Shell for both consoles, kept mounted across visits (see app.tsx); the
 * server sends only the menu items the user may open.
 */
export default function AdminLayout({ children }: PropsWithChildren) {
    const { props, url } = usePage<SharedProps>();
    const t = useT();
    const collapsed = useSidebarCollapsed();
    const [menuOpen, setMenuOpen] = useState(false);
    const { busy: leaving, run: leaveRun } = useVisitLock();
    useEffect(() => router.on('navigate', () => setMenuOpen(false)), []);
    useAdoptPreferences(props);
    // Focus the page title on real page changes only — not when list search/filters
    // update the query string, or the typing caret is stolen from the search box.
    const pathname = url.split(/[?#]/, 1)[0];
    useEffect(() => {
        document.getElementById('console-page-title')?.focus({ preventScroll: true });
    }, [pathname]);
    // Shell is h-dvh; keep the document from scrolling underneath (e.g. abspos
    // leftovers) so the only scroll surface is <main>.
    useEffect(() => {
        const html = document.documentElement;
        const { overflow: prevHtml } = html.style;
        const { overflow: prevBody } = document.body.style;
        html.style.overflow = 'hidden';
        document.body.style.overflow = 'hidden';
        return () => {
            html.style.overflow = prevHtml;
            document.body.style.overflow = prevBody;
        };
    }, []);
    const consoleName = props.console === 'platform' ? t('Platform') : t('Admin');
    const homeItem = props.menus.find((item) => !item.account && item.href.endsWith('/dashboard'));
    const homeHref = homeItem?.href ?? `${props.base}/dashboard`;
    const homeTitle = homeItem ? t(homeItem.title) : t('Dashboard');
    const impersonating = props.impersonating;

    return (
        <TooltipProvider delayDuration={200}>
            <ConfirmProvider>
                <Toaster />
                <CommandPalette />
                <div className="flex h-dvh flex-col overflow-hidden bg-white text-zinc-900 dark:bg-zinc-950 dark:text-zinc-50">
                    <SignInAgain />
                    {impersonating ? (
                        <div className="shrink-0 border-b border-amber-200 bg-amber-50 px-4 py-2 text-sm text-amber-950 dark:border-amber-900 dark:bg-amber-950 dark:text-amber-100">
                            <div className="flex flex-wrap items-center justify-between gap-2">
                                <p>
                                    {t('Viewing as {email}', { email: impersonating.email })}
                                    {impersonating.tenant ? (
                                        <span className="text-amber-800 dark:text-amber-200">
                                            {' '}
                                            ({t('tenant')} {impersonating.tenant})
                                        </span>
                                    ) : null}
                                </p>
                                <Button
                                    size="sm"
                                    variant="outline"
                                    className="border-amber-300 bg-white dark:border-amber-800 dark:bg-amber-950 dark:text-amber-100"
                                    disabled={leaving}
                                    onClick={() => leaveRun((opts) => router.post('/impersonation/leave', {}, opts))}
                                >
                                    {t('Exit impersonation')}
                                </Button>
                            </div>
                        </div>
                    ) : null}

                    <div className="flex min-h-0 flex-1">
                        <aside
                            className={cn(
                                'hidden h-full min-h-0 shrink-0 flex-col overflow-hidden border-r border-zinc-200 bg-zinc-50/40 transition-[width] duration-200 ease-linear md:flex dark:border-zinc-800 dark:bg-zinc-900/40',
                                collapsed ? 'w-14' : 'w-64',
                            )}
                        >
                            <Brand
                                collapsed={collapsed}
                                consoleName={consoleName}
                                name={props.name}
                                logoUrl={props.logo_url}
                            />
                            <Separator />
                            <NavLinks collapsed={collapsed} />
                            <div className="mt-auto shrink-0 border-t border-zinc-200 p-2 dark:border-zinc-800">
                                <NavUser collapsed={collapsed} />
                            </div>
                        </aside>

                        <div className="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden bg-white dark:bg-zinc-950">
                            <header className="flex h-14 shrink-0 items-center gap-2 border-b border-zinc-200 px-3 dark:border-zinc-800">
                                <div className="flex min-w-0 flex-1 items-center gap-2">
                                    <Sheet open={menuOpen} onOpenChange={setMenuOpen}>
                                        <SheetTrigger asChild>
                                            <Button
                                                variant="ghost"
                                                size="icon"
                                                className="h-8 w-8 md:hidden"
                                                aria-label={t('Open menu')}
                                            >
                                                <Menu className="h-4 w-4" />
                                            </Button>
                                        </SheetTrigger>
                                        <SheetContent className="w-72 p-0">
                                            <div className="shrink-0 border-b border-zinc-200 dark:border-zinc-800">
                                                <Brand
                                                    consoleName={consoleName}
                                                    name={props.name}
                                                    logoUrl={props.logo_url}
                                                />
                                                <SheetTitle className="sr-only">{props.name}</SheetTitle>
                                            </div>
                                            <div className="flex min-h-0 flex-1 flex-col overflow-hidden">
                                                <NavLinks onNavigate={() => setMenuOpen(false)} />
                                                <div className="mt-auto shrink-0 border-t border-zinc-200 p-2 dark:border-zinc-800">
                                                    <NavUser side="top" />
                                                </div>
                                            </div>
                                        </SheetContent>
                                    </Sheet>

                                    <Tooltip>
                                        <TooltipTrigger asChild>
                                            <Button
                                                type="button"
                                                variant="ghost"
                                                size="icon"
                                                className="hidden h-8 w-8 md:inline-flex"
                                                aria-label={collapsed ? t('Expand menu') : t('Collapse menu')}
                                                aria-pressed={collapsed}
                                                onClick={() => setSidebarCollapsed(!collapsed)}
                                            >
                                                <PanelLeft className="h-4 w-4" />
                                            </Button>
                                        </TooltipTrigger>
                                        <TooltipContent>
                                            {collapsed ? t('Expand menu') : t('Collapse menu')}
                                        </TooltipContent>
                                    </Tooltip>

                                    <Separator orientation="vertical" className="mr-1 hidden h-4 md:block" />
                                    {/* A phone has no room for it; the tab picker below names the page. */}
                                    <div className="hidden min-w-0 md:block">
                                        <HeaderCrumbs />
                                    </div>
                                </div>
                                <HeaderTools />
                            </header>

                            <ConsoleTabs
                                consoleKey={props.console}
                                url={url}
                                menus={props.menus}
                                homeHref={homeHref}
                                homeTitle={homeTitle}
                            />

                            <main className="min-h-0 flex-1 overflow-y-auto bg-zinc-50/50 dark:bg-zinc-900/40">
                                <div className="mx-auto flex w-full flex-col gap-4 p-4 md:gap-6 md:p-6">{children}</div>
                            </main>
                        </div>
                    </div>
                </div>
            </ConfirmProvider>
        </TooltipProvider>
    );
}

/**
 * Brings this browser in line with what the signed-in user saved on any
 * device. The server's copy wins; a choice made here is saved as it is made.
 */
function useAdoptPreferences(props: SharedProps) {
    const theme = props.user_preferences?.theme;
    const timezone = props.user_preferences?.timezone;
    useEffect(() => {
        if (isTheme(theme) && theme !== getTheme()) setTheme(theme);
    }, [theme]);
    useEffect(() => {
        if (isTimezone(timezone)) {
            if (timezone !== getTimezone()) setTimezone(timezone);
        } else {
            adoptWorkspaceTimezone(props.default_timezone);
        }
    }, [timezone, props.default_timezone]);
    useEffect(() => applyBrandColor(props.accent), [props.accent]);
}
