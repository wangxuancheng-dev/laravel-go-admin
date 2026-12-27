import { EllipsisVertical, type LucideIcon } from 'lucide-react';
import { useRef, useState, type ReactNode } from 'react';

import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { useT } from '@/lib/i18n';
import { cn } from '@/lib/utils';

// The server's reactionEmojis; it refuses any other.
export const reactionEmojis = ['👍', '❤️', '😂', '😮', '😢', '🙏'];

export type MessageAction = { label: string; icon: LucideIcon; onSelect: () => void; destructive?: boolean };

const holdMs = 450;

function ActionItems({ actions }: { actions: MessageAction[] }) {
    return actions.map((action) => (
        <DropdownMenuItem
            key={action.label}
            onSelect={action.onSelect}
            className={cn(action.destructive && 'text-red-600 focus:text-red-600 dark:text-red-400')}
        >
            <action.icon className="size-4" />
            {action.label}
        </DropdownMenuItem>
    ));
}

/** The ⋮ button beside a message, listing `actions`. */
export function MoreMenu({ actions, className }: { actions: MessageAction[]; className?: string }) {
    const t = useT();
    return (
        <DropdownMenu>
            <DropdownMenuTrigger asChild>
                <button type="button" aria-label={t('More')} title={t('More')} className={className}>
                    <EllipsisVertical className="size-3.5" />
                </button>
            </DropdownMenuTrigger>
            {/* Without this, closing takes the focus back from the edit box or dialog an action opened. */}
            <DropdownMenuContent onCloseAutoFocus={(event) => event.preventDefault()}>
                <ActionItems actions={actions} />
            </DropdownMenuContent>
        </DropdownMenu>
    );
}

/**
 * Opens a message's actions on a long press, for touch screens where hover buttons never show. A mouse keeps the
 * browser's own right-click menu, so selected text still copies the usual way.
 */
export function MessageMenu({
    actions,
    onReact,
    align,
    className,
    children,
}: {
    actions: MessageAction[];
    onReact?: (emoji: string) => void;
    align: 'start' | 'end';
    className?: string;
    children: ReactNode;
}) {
    const [open, setOpen] = useState(false);
    const timer = useRef<ReturnType<typeof setTimeout>>(undefined);
    const touching = useRef(false);
    const held = useRef(false);

    function show() {
        if (actions.length > 0 || onReact) setOpen(true);
    }

    function release() {
        clearTimeout(timer.current);
        touching.current = false;
    }

    return (
        <DropdownMenu open={open} onOpenChange={setOpen}>
            <div
                className={cn('relative pointer-coarse:select-none [-webkit-touch-callout:none]', className)}
                onTouchStart={() => {
                    clearTimeout(timer.current);
                    touching.current = true;
                    held.current = false;
                    timer.current = setTimeout(() => {
                        held.current = true;
                        show();
                    }, holdMs);
                }}
                onTouchMove={release}
                onTouchCancel={release}
                onTouchEnd={(event) => {
                    release();
                    // The lifted finger would otherwise click what it held, such as an image that opens full size.
                    if (held.current) event.preventDefault();
                }}
                onContextMenu={(event) => {
                    // Android opens its own menu on a long press; iOS doesn't send this at all.
                    if (!touching.current) return;
                    event.preventDefault();
                    held.current = true;
                    show();
                }}
            >
                {children}
                <DropdownMenuTrigger asChild>
                    <span aria-hidden tabIndex={-1} className="pointer-events-none absolute inset-0" />
                </DropdownMenuTrigger>
            </div>
            <DropdownMenuContent align={align} onCloseAutoFocus={(event) => event.preventDefault()}>
                {onReact ? (
                    <div className="flex gap-0.5 border-b border-zinc-100 p-1 dark:border-zinc-800">
                        {reactionEmojis.map((emoji) => (
                            <DropdownMenuItem
                                key={emoji}
                                onSelect={() => onReact(emoji)}
                                className="justify-center p-1.5 text-lg leading-none"
                            >
                                {emoji}
                            </DropdownMenuItem>
                        ))}
                    </div>
                ) : null}
                <ActionItems actions={actions} />
            </DropdownMenuContent>
        </DropdownMenu>
    );
}
