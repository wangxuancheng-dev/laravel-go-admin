import { createContext, useCallback, useContext, useRef, useState, type PropsWithChildren } from 'react';

import { Button } from '@/components/ui/button';
import {
    Dialog,
    DialogClose,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogTitle,
} from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { useT } from '@/lib/i18n';

export type ConfirmOptions = {
    title: string;
    description?: string;
    confirmLabel?: string;
    destructive?: boolean;
    /** Text the user must type to enable the confirm button, such as a tenant's code. */
    requireText?: string;
};

type Confirm = (options: ConfirmOptions) => Promise<boolean>;

const ConfirmContext = createContext<Confirm | null>(null);

// Hooks such as useVisitLock take useConfirm on pages without the admin
// layout; only asking there is a mistake.
const missingProvider: Confirm = () => Promise.reject(new Error('useConfirm needs a ConfirmProvider above it'));

/** Asks the user to confirm with a dialog; resolves true when they do. */
export function useConfirm(): Confirm {
    return useContext(ConfirmContext) ?? missingProvider;
}

export function ConfirmProvider({ children }: PropsWithChildren) {
    const t = useT();
    const [options, setOptions] = useState<ConfirmOptions | null>(null);
    const [typed, setTyped] = useState('');
    const resolver = useRef<(confirmed: boolean) => void>(() => {});

    const confirm = useCallback<Confirm>((next) => {
        resolver.current(false);
        setTyped('');
        setOptions(next);
        return new Promise((resolve) => {
            resolver.current = resolve;
        });
    }, []);

    function close(confirmed: boolean) {
        resolver.current(confirmed);
        resolver.current = () => {};
        setOptions(null);
    }

    const blocked = Boolean(options?.requireText) && typed !== options?.requireText;

    return (
        <ConfirmContext.Provider value={confirm}>
            {children}
            <Dialog open={options !== null} onOpenChange={(open) => !open && close(false)}>
                {options && (
                    <DialogContent>
                        <DialogTitle>{options.title}</DialogTitle>
                        {options.description && <DialogDescription>{options.description}</DialogDescription>}
                        <form
                            onSubmit={(event) => {
                                event.preventDefault();
                                if (!blocked) close(true);
                            }}
                        >
                            {options.requireText && (
                                <div className="mt-4 space-y-2">
                                    <Label htmlFor="confirm-text">
                                        {t('Type {text} to confirm', { text: options.requireText })}
                                    </Label>
                                    <Input
                                        id="confirm-text"
                                        autoComplete="off"
                                        autoFocus
                                        value={typed}
                                        onChange={(event) => setTyped(event.target.value)}
                                    />
                                </div>
                            )}
                            <DialogFooter>
                                <DialogClose asChild>
                                    <Button type="button" variant="outline">
                                        {t('Cancel')}
                                    </Button>
                                </DialogClose>
                                <Button
                                    type="submit"
                                    variant={options.destructive ? 'destructive' : 'default'}
                                    disabled={blocked}
                                >
                                    {options.confirmLabel ?? t('Confirm')}
                                </Button>
                            </DialogFooter>
                        </form>
                    </DialogContent>
                )}
            </Dialog>
        </ConfirmContext.Provider>
    );
}
