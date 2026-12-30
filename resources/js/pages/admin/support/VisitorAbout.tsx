import { router } from '@inertiajs/react';
import { Star } from 'lucide-react';
import type { ReactNode } from 'react';

import { LanguagePicker } from '@/components/chat-translate';
import { SensitiveValue } from '@/components/sensitive-value';
import { useFormatAmount } from '@/lib/amount';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { useBase } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';
import { productLabel } from '@/pages/public/members/OrderParts';

export type About = {
    device: { browser: string; os: string };
    member: { id: number; name: string; email: string; phone: string } | null;
    orders:
        | {
              number: string;
              status: string;
              amount: number;
              amount_scale: number;
              currency: string;
              product: string;
              created_at: string;
          }[]
        | null;
    /** A visitor who isn't signed in typed a member's email. */
    email_of_member: boolean;
};

export type ChatFacts = {
    id: number;
    visitor_email: string;
    visitor_language: string;
    status: string;
    visitor_ip: string | null;
    visitor_page: string | null;
    created_at: string;
    first_response_at: string | null;
    rating: number | null;
    rating_comment: string | null;
    tenant?: { id: number; name: string };
};

/** What the desk knows about who is in the open chat. */
export function VisitorAbout({ about, chat }: { about: About; chat: ChatFacts }) {
    const t = useT();
    const formatAmount = useFormatAmount();
    const formatDateTime = useFormatDateTime();
    const base = useBase();
    const { busy, run } = useVisitLock();
    const contact = (field: string, value: string) =>
        value ? (
            <SensitiveValue key={`${chat.id}-${field}`} type="support_chat" id={chat.id} field={field} value={value} />
        ) : null;
    const device = [about.device.browser, about.device.os].filter(Boolean).join(' · ');
    const rows: [string, ReactNode][] = [
        [t('Tenant'), chat.tenant?.name],
        [t('Email'), contact('visitor_email', chat.visitor_email)],
        [
            t('Language'),
            chat.status === 'open' ? (
                <LanguagePicker
                    language={chat.visitor_language}
                    ownLanguage={chat.visitor_language}
                    disabled={busy}
                    onPick={(language) =>
                        run((opts) =>
                            router.put(
                                `${base}/support/chats/${chat.id}/language`,
                                { language },
                                { ...opts, preserveScroll: true, preserveState: true },
                            ),
                        )
                    }
                />
            ) : (
                chat.visitor_language
            ),
        ],
        [t('IP address'), chat.visitor_ip],
        [t('Device'), device],
        [
            t('Came from'),
            chat.visitor_page ? (
                <a href={chat.visitor_page} target="_blank" rel="noreferrer" className="break-all underline">
                    {chat.visitor_page}
                </a>
            ) : null,
        ],
        [t('Started'), formatDateTime(chat.created_at)],
        [t('First reply'), chat.first_response_at ? formatDateTime(chat.first_response_at) : null],
        [
            t('Rating'),
            chat.rating ? (
                <span>
                    <span className="inline-flex items-center gap-0.5">
                        {chat.rating}
                        <Star className="size-3 fill-current" />
                    </span>
                    {chat.rating_comment ? ` · ${chat.rating_comment}` : ''}
                </span>
            ) : null,
        ],
    ];

    return (
        <div className="space-y-5 p-4 text-sm">
            <h3 className="text-xs font-medium tracking-wide text-zinc-500 uppercase dark:text-zinc-400">
                {t('Visitor')}
            </h3>
            <Facts rows={rows} />
            {about.email_of_member ? (
                <p className="text-xs text-amber-700 dark:text-amber-400">
                    {t('This email belongs to a member, but the visitor is not signed in. Check who they are first.')}
                </p>
            ) : null}
            {about.member ? (
                <div className="space-y-2">
                    <h3 className="text-xs font-medium tracking-wide text-zinc-500 uppercase dark:text-zinc-400">
                        {t('Member')}
                    </h3>
                    <Facts
                        rows={[
                            [t('Name'), about.member.name],
                            [t('Email'), contact('member_email', about.member.email)],
                            [t('Phone'), contact('member_phone', about.member.phone)],
                        ]}
                    />
                    {about.orders && about.orders.length > 0 ? (
                        <ul className="divide-y divide-zinc-200 dark:divide-zinc-800">
                            {about.orders.map((o) => (
                                <li key={o.number} className="py-1.5">
                                    <div className="flex justify-between gap-2">
                                        <span className="truncate">{productLabel(o.product)}</span>
                                        <span>{formatAmount(o.amount, o.amount_scale, o.currency)}</span>
                                    </div>
                                    <div className="text-xs text-zinc-500 dark:text-zinc-400">
                                        {o.number} · {t(o.status)} · {formatDateTime(o.created_at)}
                                    </div>
                                </li>
                            ))}
                        </ul>
                    ) : null}
                </div>
            ) : null}
        </div>
    );
}

function Facts({ rows }: { rows: [string, ReactNode][] }) {
    return (
        <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-2">
            {rows
                .filter(([, value]) => value)
                .map(([label, value]) => (
                    <div key={label} className="contents">
                        <dt className="text-zinc-500 dark:text-zinc-400">{label}</dt>
                        <dd className="min-w-0">{value}</dd>
                    </div>
                ))}
        </dl>
    );
}
