import { brandInitials } from '@/lib/brand';

export function Brand({
    collapsed,
    consoleName,
    name,
    logoUrl,
}: {
    collapsed?: boolean;
    consoleName: string;
    name: string;
    logoUrl?: string | null;
}) {
    const mark = brandInitials(name);
    const logo = logoUrl ? (
        <img src={logoUrl} alt="" className="h-8 w-8 shrink-0 rounded-lg object-contain" />
    ) : (
        <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-primary text-xs font-semibold text-primary-foreground">
            {mark}
        </div>
    );

    if (collapsed) {
        return <div className="flex h-14 items-center justify-center px-2">{logo}</div>;
    }

    return (
        <div className="flex h-14 items-center gap-2 px-3">
            {logo}
            <div className="min-w-0 leading-tight">
                <div className="truncate text-sm font-semibold">{name}</div>
                <div className="truncate text-xs text-zinc-500 dark:text-zinc-400">{consoleName}</div>
            </div>
        </div>
    );
}
