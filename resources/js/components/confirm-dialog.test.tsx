import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vite-plus/test';

import { ConfirmProvider, useConfirm, type ConfirmOptions } from '@/components/confirm-dialog';
import { setLocale } from '@/lib/i18n';

function Harness({ options, onResult }: { options: ConfirmOptions; onResult: (confirmed: boolean) => void }) {
    const confirm = useConfirm();
    return <button onClick={async () => onResult(await confirm(options))}>open</button>;
}

function open(options: ConfirmOptions) {
    const results: boolean[] = [];
    render(
        <ConfirmProvider>
            <Harness options={options} onResult={(confirmed) => results.push(confirmed)} />
        </ConfirmProvider>,
    );
    fireEvent.click(screen.getByText('open'));
    return results;
}

describe('ConfirmProvider', () => {
    afterEach(cleanup);
    void setLocale('en');

    it('resolves true when confirmed', async () => {
        const results = open({ title: 'Delete "Acme"?', confirmLabel: 'Delete' });

        await act(async () => fireEvent.click(await screen.findByRole('button', { name: 'Delete' })));

        expect(results).toEqual([true]);
    });

    it('resolves false when cancelled', async () => {
        const results = open({ title: 'Delete "Acme"?' });

        await act(async () => fireEvent.click(await screen.findByRole('button', { name: 'Cancel' })));

        expect(results).toEqual([false]);
    });

    it('waits for the required text before confirming', async () => {
        const results = open({
            title: 'Delete tenant?',
            confirmLabel: 'Delete tenant',
            requireText: 'acme',
        });
        const button = await screen.findByRole('button', { name: 'Delete tenant' });

        expect(button).toHaveProperty('disabled', true);
        fireEvent.change(screen.getByLabelText('Type acme to confirm'), {
            target: { value: 'acme' },
        });
        expect(button).toHaveProperty('disabled', false);

        await act(async () => fireEvent.click(button));
        expect(results).toEqual([true]);
    });
});
