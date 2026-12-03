import type { ReactNode } from 'react';

export function PageHeader({ title, actions }: { title: string; actions?: ReactNode }) {
    return (
        <header className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-zinc-200 bg-white px-6 py-4">
            <h1 className="text-xl font-semibold tracking-tight">{title}</h1>
            {actions}
        </header>
    );
}
