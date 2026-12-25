import { DateRangePicker } from '@/components/date-picker';
import { EmptyState } from '@/components/empty-state';
import { FilterField, ListFilters } from '@/components/list-filters';
import { Page } from '@/components/page';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { formatDuration, useT, type Translate } from '@/lib/i18n';
import { useListQuery } from '@/lib/list-query';
import { useTimezone } from '@/lib/timezone';
import { useBase } from '@/lib/utils';

type Stats = {
    chats: number;
    closed: number;
    rated: number;
    first_response: number;
    duration: number;
    rating: number;
};

type AgentStats = Stats & { id: number; name: string };

type TagCount = { tag: string; chats: number };

export default function SupportStats({
    filter,
    total,
    agents,
    tags,
    capped,
}: {
    filter: { from: string; to: string };
    total: Stats;
    agents: AgentStats[];
    tags: TagCount[];
    capped: boolean;
}) {
    const t = useT();
    const base = useBase();
    const timezone = useTimezone();
    const list = useListQuery(
        `${base}/support/stats`,
        { from: filter.from, to: filter.to },
        { fixed: { tz: timezone } },
    );
    const cells = figures(t, total);

    return (
        <Page
            title={t('Support stats')}
            breadcrumbs={[{ label: t('Support'), href: `${base}/support/chats` }, { label: t('Stats') }]}
        >
            <div className="space-y-4">
                <ListFilters list={list} fields={{ from: { label: t('From') }, to: { label: t('To') } }}>
                    <FilterField id="date_range" label={t('Started between')}>
                        <DateRangePicker
                            id="date_range"
                            className="h-8 w-full min-w-0 sm:w-72"
                            from={list.values.from}
                            to={list.values.to}
                            onChange={({ from, to }) => list.set({ from, to })}
                        />
                    </FilterField>
                </ListFilters>
                {capped ? (
                    <p className="text-sm text-amber-700 dark:text-amber-400">
                        {t('Only the latest 10,000 chats are counted. Narrow the dates.')}
                    </p>
                ) : null}
                <div className="grid gap-4 sm:grid-cols-3 lg:grid-cols-6">
                    {cells.map(([label, value]) => (
                        <Card key={label}>
                            <CardHeader className="pb-2">
                                <CardTitle className="text-sm font-normal text-zinc-500 dark:text-zinc-400">
                                    {label}
                                </CardTitle>
                            </CardHeader>
                            <CardContent className="text-2xl font-semibold">{value}</CardContent>
                        </Card>
                    ))}
                </div>
                <Card>
                    <CardContent className="p-0">
                        {agents.length === 0 ? (
                            <EmptyState title={t('No chats in this range.')} />
                        ) : (
                            <Table>
                                <TableHeader>
                                    <TableRow>
                                        <TableHead>{t('Agent')}</TableHead>
                                        {cells.map(([label]) => (
                                            <TableHead key={label}>{label}</TableHead>
                                        ))}
                                    </TableRow>
                                </TableHeader>
                                <TableBody>
                                    {agents.map((a) => (
                                        <TableRow key={a.id}>
                                            <TableCell className="font-medium">{a.name}</TableCell>
                                            {figures(t, a).map(([label, value]) => (
                                                <TableCell key={label}>{value}</TableCell>
                                            ))}
                                        </TableRow>
                                    ))}
                                </TableBody>
                            </Table>
                        )}
                    </CardContent>
                </Card>
                {tags.some((row) => row.tag !== '') ? (
                    <Card>
                        <CardContent className="p-0">
                            <Table>
                                <TableHeader>
                                    <TableRow>
                                        <TableHead>{t('Category')}</TableHead>
                                        <TableHead>{t('Chats')}</TableHead>
                                        <TableHead>{t('Share')}</TableHead>
                                    </TableRow>
                                </TableHeader>
                                <TableBody>
                                    {tags.map((row) => (
                                        <TableRow key={row.tag}>
                                            <TableCell className="font-medium">
                                                {row.tag || (
                                                    <span className="text-zinc-500 dark:text-zinc-400">
                                                        {t('Uncategorized')}
                                                    </span>
                                                )}
                                            </TableCell>
                                            <TableCell>{row.chats}</TableCell>
                                            <TableCell>{Math.round((row.chats / total.chats) * 100)}%</TableCell>
                                        </TableRow>
                                    ))}
                                </TableBody>
                            </Table>
                        </CardContent>
                    </Card>
                ) : null}
            </div>
        </Page>
    );
}

function figures(t: Translate, s: Stats): [string, string][] {
    const seconds = (n: number) => (n > 0 ? formatDuration(Math.round(n) * 1000, t) : '—');
    return [
        [t('Chats'), String(s.chats)],
        [t('Ended'), String(s.closed)],
        [t('Avg. first reply'), seconds(s.first_response)],
        [t('Avg. length'), seconds(s.duration)],
        [t('Ratings'), String(s.rated)],
        [t('Avg. rating'), s.rated > 0 ? s.rating.toFixed(1) : '—'],
    ];
}
