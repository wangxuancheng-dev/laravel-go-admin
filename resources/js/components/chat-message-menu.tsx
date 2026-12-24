import type { LucideIcon } from 'lucide-react';
import { useRef, useState, type ReactNode } from 'react';

import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { cn } from '@/lib/utils';

export type MessageAction = { label: string; icon: LucideIcon; onSelect: () => void; destructive?: boolean };

const holdMs = 450;

/**
 * Opens a message's actions on a long press, for touch screens where hover buttons never show. A mouse keeps the
 * browser's own right-click menu, so selected text still copies the usual way.
 */
export function MessageMenu({
    actions,
    align,
    className,
    children,
}: {
    actions: MessageAction[];
    align: 'start' | 'end';
    className?: string;
    children: ReactNode;
}) {
    const [open, setOpen] = useState(false);
    const timer = useRef<ReturnType<typeof setTimeout>>(undefined);
    const touching = useRef(false);
    const held = useRef(false);

    function show() {
        if (actions.length > 0) setOpen(true);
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
                {actions.map((action) => (
                    <DropdownMenuItem
                        key={action.label}
                        onSelect={action.onSelect}
                        className={cn(action.destructive && 'text-red-600 focus:text-red-600 dark:text-red-400')}
                    >
                        <action.icon className="size-4" />
                        {action.label}
                    </DropdownMenuItem>
                ))}
            </DropdownMenuContent>
        </DropdownMenu>
    );
}
