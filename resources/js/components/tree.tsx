import { ChevronDown, ChevronRight } from 'lucide-react';
import { useState, type ReactNode } from 'react';

import { cn } from '@/lib/utils';

export type TreeNode = {
    id: string;
    label: ReactNode;
    children?: TreeNode[];
};

function TreeItem({
    node,
    depth,
    selectedId,
    onSelect,
    defaultExpanded,
}: {
    node: TreeNode;
    depth: number;
    selectedId?: string;
    onSelect?: (id: string) => void;
    defaultExpanded?: boolean;
}) {
    const hasChildren = Boolean(node.children?.length);
    const [open, setOpen] = useState(Boolean(defaultExpanded));
    const selected = selectedId === node.id;

    return (
        <div>
            <div
                className={cn(
                    'flex items-center gap-1 rounded-md px-2 py-1 text-sm hover:bg-zinc-50 dark:hover:bg-zinc-900 dark:bg-zinc-900',
                    selected && 'bg-zinc-100 dark:bg-zinc-800 font-medium text-zinc-900 dark:text-zinc-50',
                )}
                style={{ paddingLeft: `${depth * 12 + 8}px` }}
            >
                {hasChildren ? (
                    <button
                        type="button"
                        className="rounded p-0.5 text-zinc-400 dark:text-zinc-500 hover:text-zinc-700 dark:hover:text-zinc-300"
                        aria-expanded={open}
                        onClick={() => setOpen((value) => !value)}
                    >
                        {open ? <ChevronDown className="h-4 w-4" /> : <ChevronRight className="h-4 w-4" />}
                    </button>
                ) : (
                    <span className="w-5" />
                )}
                <button type="button" className="min-w-0 flex-1 truncate text-left" onClick={() => onSelect?.(node.id)}>
                    {node.label}
                </button>
            </div>
            {hasChildren && open
                ? node.children!.map((child) => (
                      <TreeItem
                          key={child.id}
                          node={child}
                          depth={depth + 1}
                          selectedId={selectedId}
                          onSelect={onSelect}
                          defaultExpanded={defaultExpanded}
                      />
                  ))
                : null}
        </div>
    );
}

/** Lightweight expandable tree for dictionaries, menus, and similar hierarchies. */
export function Tree({
    nodes,
    selectedId,
    onSelect,
    defaultExpanded = false,
    className,
}: {
    nodes: TreeNode[];
    selectedId?: string;
    onSelect?: (id: string) => void;
    defaultExpanded?: boolean;
    className?: string;
}) {
    return (
        <div
            className={cn(
                'rounded-md border border-zinc-200 dark:border-zinc-800 bg-white dark:bg-zinc-900 py-1',
                className,
            )}
        >
            {nodes.map((node) => (
                <TreeItem
                    key={node.id}
                    node={node}
                    depth={0}
                    selectedId={selectedId}
                    onSelect={onSelect}
                    defaultExpanded={defaultExpanded}
                />
            ))}
        </div>
    );
}
