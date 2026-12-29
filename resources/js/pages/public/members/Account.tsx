import { Link, usePage } from '@inertiajs/react';
import { BadgeCheck, Mail, MessageCircle, Phone } from 'lucide-react';

import { InstallAppButton } from '@/components/install-app-button';
import { PageTitle } from '@/components/page-title';
import { SiteShell } from '@/components/site-shell';
import { Button } from '@/components/ui/button';
import { intlOf, useLocale, useT } from '@/lib/i18n';
import type { SharedProps } from '@/types';

import { EmailForm, PasswordForm, PhoneForm, ProfileForm, type AccountMember } from './AccountForms';
import { DeleteAccount } from './DeleteAccount';
import { OrderList, SitePanel, type MemberOrder } from './OrderParts';

function Contact({ icon: Icon, value, verified }: { icon: typeof Mail; value: string; verified: boolean }) {
    const t = useT();
    return (
        <li className="flex items-center gap-3 text-sm">
            <Icon className="size-4 shrink-0 text-muted-foreground" />
            <span className="min-w-0 flex-1 truncate">{value || <span className="text-muted-foreground">-</span>}</span>
            {value && verified ? (
                <span title={t('Verified')} className="text-emerald-600 dark:text-emerald-400">
                    <BadgeCheck className="size-4" />
                </span>
            ) : null}
        </li>
    );
}

export default function MemberAccount({
    member,
    orders = [],
    phone_login = false,
}: {
    member: AccountMember;
    orders?: MemberOrder[];
    phone_login?: boolean;
}) {
    const t = useT();
    const locale = useLocale();
    const { support_page } = usePage<SharedProps>().props;

    return (
        <SiteShell>
            <PageTitle title={t('My account')} />
            <div className="mb-8 flex flex-wrap items-center gap-4">
                <span className="flex size-14 shrink-0 items-center justify-center rounded-2xl bg-primary text-xl font-semibold text-primary-foreground shadow-sm">
                    {(member.name.trim()[0] ?? '?').toUpperCase()}
                </span>
                <div className="min-w-0 flex-1">
                    <h1 className="truncate text-2xl font-semibold tracking-tight">
                        {t('Hi, {name}', { name: member.name })}
                    </h1>
                    <p className="mt-0.5 text-sm text-muted-foreground">
                        {t('Member since {date}', {
                            date: new Date(member.created_at).toLocaleDateString(intlOf(locale)),
                        })}
                    </p>
                </div>
                <InstallAppButton size="sm" />
            </div>

            <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_18rem]">
                <div className="grid content-start gap-6">
                    <SitePanel
                        title={t('Recent orders')}
                        action={
                            orders.length > 0 ? (
                                <Link
                                    href="/members/orders"
                                    className="text-xs font-medium text-muted-foreground hover:text-foreground"
                                >
                                    {t('View all')}
                                </Link>
                            ) : null
                        }
                    >
                        <OrderList orders={orders} />
                    </SitePanel>
                    <ProfileForm member={member} />
                    <EmailForm member={member} />
                    {phone_login ? <PhoneForm member={member} /> : null}
                    <PasswordForm member={member} />
                </div>

                <aside className="grid content-start gap-6">
                    <SitePanel title={t('Sign-in details')}>
                        <ul className="grid gap-3 p-5">
                            <Contact icon={Mail} value={member.email} verified={member.email_verified} />
                            <Contact icon={Phone} value={member.phone} verified={member.phone_verified} />
                        </ul>
                    </SitePanel>
                    {support_page ? (
                        <div className="relative overflow-hidden rounded-2xl bg-zinc-950 p-5 text-white dark:bg-zinc-900 dark:ring-1 dark:ring-white/10">
                            <div className="pointer-events-none absolute -top-16 -right-16 size-40 rounded-full bg-primary opacity-50 blur-2xl dark:opacity-25" />
                            <MessageCircle className="relative size-5 text-white/70" />
                            <p className="relative mt-3 font-semibold">{t('Need help?')}</p>
                            <p className="relative mt-1 text-sm text-white/60">
                                {t('Chat with us about an order or your account.')}
                            </p>
                            <Button
                                asChild
                                size="sm"
                                className="relative mt-4 bg-white text-zinc-900 hover:bg-white/90"
                            >
                                <a href="/support">{t('Contact support')}</a>
                            </Button>
                        </div>
                    ) : null}
                    <DeleteAccount hasPassword={member.has_password} className="text-muted-foreground" />
                </aside>
            </div>
        </SiteShell>
    );
}
