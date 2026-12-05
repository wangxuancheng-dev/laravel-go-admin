import { Link } from '@inertiajs/react';

import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';

/** A headline number; with href it opens the list behind it. */
export function StatCard({ title, value, href }: { title: string; value: number; href?: string }) {
    const card = (
        <Card
            className={
                href
                    ? 'transition-colors hover:border-zinc-300 hover:bg-zinc-50 dark:hover:border-zinc-700 dark:hover:bg-zinc-800/50'
                    : undefined
            }
        >
            <CardHeader>
                <CardTitle className="text-sm font-medium text-zinc-500 dark:text-zinc-400">{title}</CardTitle>
            </CardHeader>
            <CardContent>
                <div className="text-3xl font-semibold tracking-tight">{value.toLocaleString()}</div>
            </CardContent>
        </Card>
    );
    return href ? (
        <Link
            href={href}
            className="block rounded-xl focus-visible:ring-2 focus-visible:ring-zinc-400 focus-visible:outline-none dark:focus-visible:ring-zinc-500"
        >
            {card}
        </Link>
    ) : (
        card
    );
}
