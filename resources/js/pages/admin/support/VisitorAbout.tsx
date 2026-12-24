import { Star } from 'lucide-react';
import type { ReactNode } from 'react';

import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useFormatDateTime, useT } from '@/lib/i18n';

export type About = {
    device: { browser: string; os: string };
    member: { id: number; name: string; email: string; phone: string } | null;
    orders:
        | { number: string; status: string; amount: number; currency: string; product: string; created_at: string }[]
        | null;
};

export type ChatFacts = {
    visitor_email: string;
    visitor_language: string;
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
    const formatDateTime = useFormatDateTime();
    const device = [about.device.browser, about.device.os].filter(Boolean).join(' · ');
    const rows: [string, ReactNode][] = [
        [t('Tenant'), chat.tenant?.name],
        [t('Email'), chat.visitor_email],
        [t('Language'), chat.visitor_language],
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
        <Card>
            <CardHeader>
                <CardTitle>{t('Visitor')}</CardTitle>
            </CardHeader>
            <CardContent className="space-y-4 text-sm">
                <Facts rows={rows} />
                {about.member ? (
                    <div className="space-y-2">
                        <h3 className="font-medium">{t('Member')}</h3>
                        <Facts
                            rows={[
                                [t('Name'), about.member.name],
                                [t('Email'), about.member.email],
                                [t('Phone'), about.member.phone],
                            ]}
                        />
                        {about.orders && about.orders.length > 0 ? (
                            <ul className="divide-y divide-zinc-200 dark:divide-zinc-800">
                                {about.orders.map((o) => (
                                    <li key={o.number} className="py-1.5">
                                        <div className="flex justify-between gap-2">
                                            <span className="truncate">{o.product || o.number}</span>
                                            <span>{`${o.amount.toLocaleString()} ${o.currency.toUpperCase()}`}</span>
                                        </div>
                                        <div className="text-xs text-zinc-500 dark:text-zinc-400">
                                            {o.number} · {o.status} · {o.created_at}
                                        </div>
                                    </li>
                                ))}
                            </ul>
                        ) : null}
                    </div>
                ) : null}
            </CardContent>
        </Card>
    );
}

function Facts({ rows }: { rows: [string, ReactNode][] }) {
    return (
        <dl className="grid grid-cols-[auto_1fr] gap-x-3 gap-y-1">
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
