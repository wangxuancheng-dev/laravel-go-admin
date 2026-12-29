import { Link, router, usePage } from '@inertiajs/react';
import { LogOut, MessageCircle, Newspaper, Package, UserRound } from 'lucide-react';
import { useEffect, useState, type ReactNode } from 'react';

import { AppUpdateNotice } from '@/components/app-update-notice';
import { LocaleSwitcher } from '@/components/locale-switcher';
import { ThemeSwitcher } from '@/components/theme-switcher';
import { Toaster } from '@/components/toaster';
import { Button } from '@/components/ui/button';
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuLabel,
    DropdownMenuSeparator,
    DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { useT } from '@/lib/i18n';
import '@/lib/install-app';
import { useMemberApp, useMemberPush } from '@/lib/member-app';
import { cn } from '@/lib/utils';
import type { SharedProps } from '@/types';

function initials(name: string): string {
    return (name.trim()[0] ?? '?').toUpperCase();
}

/** The workspace's logo and name; a lettered tile stands in for a missing logo. */
export function SiteBrand({ className, inverted = false }: { className?: string; inverted?: boolean }) {
    const { name, logo_url } = usePage<SharedProps>().props;
    return (
        <span className={cn('flex min-w-0 items-center gap-2.5', className)}>
            {logo_url ? (
                <img src={logo_url} alt="" className="size-8 shrink-0 rounded-lg object-contain" />
            ) : (
                <span
                    className={cn(
                        'flex size-8 shrink-0 items-center justify-center rounded-lg text-sm font-semibold',
                        inverted ? 'bg-white/15 text-white ring-1 ring-white/20' : 'bg-primary text-primary-foreground',
                    )}
                >
                    {initials(name)}
                </span>
            )}
            <span className="truncate font-semibold tracking-tight">{name}</span>
        </span>
    );
}

function useSiteLinks() {
    const t = useT();
    const { member_auth, articles_page } = usePage<SharedProps>().props;
    const links: { href: string; label: string; icon: typeof UserRound }[] = [];
    if (articles_page) links.push({ href: '/articles', label: t('Articles'), icon: Newspaper });
    if (member_auth?.member) {
        links.push({ href: '/members/account', label: t('My account'), icon: UserRound });
        links.push({ href: '/members/orders', label: t('My orders'), icon: Package });
    }
    return links;
}

function SiteNav({ className }: { className?: string }) {
    const { url } = usePage();
    const links = useSiteLinks();
    if (links.length === 0) return null;
    return (
        <nav className={cn('flex items-center gap-1', className)}>
            {links.map(({ href, label, icon: Icon }) => {
                const active = url === href || url.startsWith(href + '/') || url.startsWith(href + '?');
                return (
                    <Link
                        key={href}
                        href={href}
                        aria-current={active ? 'page' : undefined}
                        className={cn(
                            'flex shrink-0 items-center gap-1.5 rounded-full px-3 py-1.5 text-sm transition-colors',
                            active
                                ? 'bg-zinc-900/5 font-medium text-foreground dark:bg-white/10'
                                : 'text-muted-foreground hover:text-foreground',
                        )}
                    >
                        <Icon className="size-4" />
                        {label}
                    </Link>
                );
            })}
        </nav>
    );
}

function MemberMenu() {
    const t = useT();
    const { member_auth } = usePage<SharedProps>().props;
    if (!member_auth?.enabled) return null;
    const member = member_auth.member;
    if (!member) {
        return (
            <div className="ml-1 flex items-center gap-1">
                <Button asChild variant="ghost" size="sm">
                    <Link href="/members/login">{t('Sign in')}</Link>
                </Button>
                <Button asChild size="sm" className="hidden rounded-full sm:inline-flex">
                    <Link href="/members/register">{t('Create account')}</Link>
                </Button>
            </div>
        );
    }
    return (
        <DropdownMenu>
            <DropdownMenuTrigger asChild>
                <button
                    type="button"
                    className="ml-1 flex items-center gap-2 rounded-full py-1 pr-1 pl-1 text-sm transition-colors hover:bg-zinc-900/5 sm:pr-3 dark:hover:bg-white/10"
                >
                    <span className="flex size-7 items-center justify-center rounded-full bg-primary text-xs font-semibold text-primary-foreground">
                        {initials(member.name)}
                    </span>
                    <span className="hidden max-w-32 truncate sm:inline">{member.name}</span>
                </button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="w-56">
                <DropdownMenuLabel className="font-normal">
                    <p className="truncate text-sm font-medium">{member.name}</p>
                    {member.email ? <p className="truncate text-xs text-muted-foreground">{member.email}</p> : null}
                </DropdownMenuLabel>
                <DropdownMenuSeparator />
                <DropdownMenuItem asChild>
                    <Link href="/members/account">
                        <UserRound /> {t('My account')}
                    </Link>
                </DropdownMenuItem>
                <DropdownMenuItem asChild>
                    <Link href="/members/orders">
                        <Package /> {t('My orders')}
                    </Link>
                </DropdownMenuItem>
                <DropdownMenuSeparator />
                <DropdownMenuItem onSelect={() => router.post('/members/logout')}>
                    <LogOut /> {t('Sign out')}
                </DropdownMenuItem>
            </DropdownMenuContent>
        </DropdownMenu>
    );
}

/**
 * The chat button in the corner. Like the one other sites embed (widget.go),
 * it opens the chat in its own window, which reports unread messages back.
 */
function SupportButton() {
    const t = useT();
    const { component, props } = usePage<SharedProps>();
    const [unread, setUnread] = useState(0);
    const inApp = useMemberApp();
    useEffect(() => {
        const onMessage = (event: MessageEvent) => {
            if (event.origin === window.location.origin && event.data?.type === 'support-unread') {
                setUnread(Number(event.data.count) || 0);
            }
        };
        window.addEventListener('message', onMessage);
        return () => window.removeEventListener('message', onMessage);
    }, []);
    // Agents see the address a chat was opened from; this page's holds the reset token.
    if (!props.support_page || component === 'public/members/ResetPassword') return null;
    return (
        <button
            type="button"
            title={t('Contact support')}
            aria-label={
                unread > 0
                    ? `${t('Contact support')} (${t('{count} unread', { count: unread })})`
                    : t('Contact support')
            }
            onClick={() => {
                const url = `/support?from=${encodeURIComponent(window.location.href)}`;
                // An app hands new windows to the browser, where nobody is signed in.
                if (inApp) window.location.assign(url);
                else window.open(url, 'support-chat', 'width=420,height=680')?.focus();
            }}
            className="fixed right-5 bottom-5 z-40 flex size-14 items-center justify-center rounded-full bg-primary text-primary-foreground shadow-lg transition-transform hover:scale-105 focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:outline-none"
        >
            <MessageCircle className="size-6" />
            {unread > 0 ? (
                <span className="absolute -top-1 -right-1 min-w-5 rounded-full bg-red-500 px-1.5 text-center text-xs leading-5 font-semibold text-white">
                    {unread}
                </span>
            ) : null}
        </button>
    );
}

/** The workspace's privacy policy, which app stores require an app to show; absent until Settings name one. */
function PrivacyLink() {
    const t = useT();
    const { privacy_url } = usePage<SharedProps>().props;
    if (!privacy_url) return null;
    return (
        <a href={privacy_url} className="underline-offset-4 hover:underline">
            {t('Privacy policy')}
        </a>
    );
}

/** The page frame for a workspace's visitors and members: header, navigation and footer. */
export function SiteShell({ children, className }: { children: ReactNode; className?: string }) {
    const { name, member_auth } = usePage<SharedProps>().props;
    useMemberPush(member_auth?.member?.id);
    return (
        <div className="flex min-h-screen flex-col bg-zinc-50 text-zinc-900 dark:bg-zinc-950 dark:text-zinc-50">
            <Toaster />
            <AppUpdateNotice />
            <header className="sticky top-0 z-30 border-b border-zinc-200/70 bg-white/80 backdrop-blur-md dark:border-white/10 dark:bg-zinc-950/80">
                <div className="mx-auto flex h-14 max-w-5xl items-center gap-6 px-4 sm:px-6">
                    <Link href="/" className="min-w-0">
                        <SiteBrand />
                    </Link>
                    <SiteNav className="hidden md:flex" />
                    <div className="ml-auto flex items-center gap-0.5">
                        <LocaleSwitcher />
                        <ThemeSwitcher />
                        <MemberMenu />
                    </div>
                </div>
                <SiteNav className="-mt-1 overflow-x-auto px-3 pb-2 md:hidden" />
            </header>
            <main className={cn('mx-auto w-full max-w-5xl flex-1 px-4 py-8 sm:px-6 sm:py-12', className)}>
                {children}
            </main>
            <footer className="border-t border-zinc-200/70 py-6 text-center text-xs text-muted-foreground dark:border-white/10">
                <div className="flex justify-center gap-4">
                    <span>
                        © {new Date().getFullYear()} {name}
                    </span>
                    <PrivacyLink />
                </div>
            </footer>
            <SupportButton />
        </div>
    );
}

/**
 * The sign-in, register and password pages: the brand on a dark panel
 * beside the form on wide screens, the form alone on phones.
 */
export function SiteAuthShell({
    title,
    description,
    children,
    footer,
}: {
    title: string;
    description?: ReactNode;
    children: ReactNode;
    footer?: ReactNode;
}) {
    const t = useT();
    const { name } = usePage<SharedProps>().props;
    return (
        <div className="grid min-h-screen bg-white text-zinc-900 lg:grid-cols-[minmax(0,5fr)_minmax(0,7fr)] dark:bg-zinc-950 dark:text-zinc-50">
            <aside className="relative hidden overflow-hidden bg-zinc-950 p-10 text-white lg:flex lg:flex-col">
                <div className="pointer-events-none absolute -top-40 -left-40 size-[32rem] rounded-full bg-white opacity-[0.07] blur-3xl" />
                <div className="pointer-events-none absolute -top-32 -left-32 size-[28rem] rounded-full bg-primary opacity-40 blur-3xl dark:opacity-20" />
                <div className="pointer-events-none absolute -right-24 -bottom-40 size-[24rem] rounded-full bg-primary opacity-25 blur-3xl dark:opacity-10" />
                <div
                    className="pointer-events-none absolute inset-0 opacity-[0.07]"
                    style={{
                        backgroundImage:
                            'linear-gradient(to right, white 1px, transparent 1px), linear-gradient(to bottom, white 1px, transparent 1px)',
                        backgroundSize: '44px 44px',
                        maskImage: 'radial-gradient(ellipse at center, black 30%, transparent 75%)',
                    }}
                />
                <Link href="/" className="relative">
                    <SiteBrand inverted />
                </Link>
                <div className="relative mt-auto max-w-sm">
                    <p className="text-3xl leading-tight font-semibold tracking-tight">
                        {t('Welcome to {name}', { name })}
                    </p>
                    <p className="mt-3 text-sm leading-relaxed text-white/60">
                        {t('Your orders, payments and support conversations, all in one place.')}
                    </p>
                </div>
            </aside>
            <section className="flex min-h-screen flex-col">
                <div className="flex items-center justify-between gap-3 p-4 sm:px-6">
                    <Link href="/" className="min-w-0 lg:invisible">
                        <SiteBrand />
                    </Link>
                    <div className="flex items-center gap-0.5">
                        <LocaleSwitcher />
                        <ThemeSwitcher />
                    </div>
                </div>
                <div className="flex flex-1 items-center justify-center px-6 pt-4 pb-16">
                    <div className="w-full max-w-sm">
                        <h1 className="text-2xl font-semibold tracking-tight">{title}</h1>
                        {description ? <div className="mt-1.5 text-sm text-muted-foreground">{description}</div> : null}
                        <div className="mt-8">{children}</div>
                        {footer ? <div className="mt-8 text-center text-sm text-muted-foreground">{footer}</div> : null}
                        <div className="mt-6 text-center text-xs text-muted-foreground">
                            <PrivacyLink />
                        </div>
                    </div>
                </div>
            </section>
            <SupportButton />
        </div>
    );
}

/** A quiet text link for the auth pages' footers. */
export function AuthLink({ href, children }: { href: string; children: ReactNode }) {
    return (
        <Link href={href} className="font-medium text-foreground underline-offset-4 hover:underline">
            {children}
        </Link>
    );
}
