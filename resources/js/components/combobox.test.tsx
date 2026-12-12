import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { useState } from 'react';
import { afterEach, describe, expect, it } from 'vite-plus/test';

import { Combobox, MultiCombobox, splitList } from '@/components/combobox';
import { setLocale } from '@/lib/i18n';

const options = [
    { value: 'free', label: 'Free' },
    { value: 'pro', label: 'Pro' },
    { value: 'enterprise', label: 'Enterprise' },
];

function Single() {
    const [value, setValue] = useState('');
    return (
        <>
            <Combobox id="plan" options={options} value={value} onChange={setValue} />
            <output>{value}</output>
        </>
    );
}

function Multi({ creatable = false }: { creatable?: boolean }) {
    const [value, setValue] = useState<string[]>([]);
    return (
        <>
            <MultiCombobox id="plans" creatable={creatable} options={options} value={value} onChange={setValue} />
            <output>{value.join(',')}</output>
        </>
    );
}

describe('Combobox', () => {
    afterEach(cleanup);
    void setLocale('en');

    it('filters options by the search text and picks one', () => {
        render(<Single />);
        fireEvent.click(screen.getByRole('combobox'));
        fireEvent.change(screen.getByLabelText('Search'), {
            target: { value: 'ent' },
        });

        expect(screen.getAllByRole('option').map((o) => o.textContent)).toEqual(['Enterprise']);

        fireEvent.click(screen.getByRole('option', { name: 'Enterprise' }));
        expect(screen.getByRole('status').textContent).toBe('enterprise');
        expect(screen.queryByRole('listbox')).toBeNull();
    });

    it('picks the highlighted option with the keyboard', () => {
        render(<Single />);
        fireEvent.click(screen.getByRole('combobox'));
        const search = screen.getByLabelText('Search');
        fireEvent.keyDown(search, { key: 'ArrowDown' });
        fireEvent.keyDown(search, { key: 'Enter' });

        expect(screen.getByRole('status').textContent).toBe('pro');
    });
});

describe('MultiCombobox', () => {
    afterEach(cleanup);

    it('toggles several values and stays open', () => {
        render(<Multi />);
        fireEvent.click(screen.getByRole('combobox'));
        fireEvent.click(screen.getByRole('option', { name: 'Free' }));
        fireEvent.click(screen.getByRole('option', { name: 'Pro' }));
        fireEvent.click(screen.getByRole('option', { name: 'Free' }));

        expect(screen.getByRole('status').textContent).toBe('pro');
        expect(screen.getByRole('listbox')).toBeTruthy();
    });

    it('adds a typed value when creatable', () => {
        render(<Multi creatable />);
        fireEvent.click(screen.getByRole('combobox'));
        fireEvent.change(screen.getByLabelText('Search'), {
            target: { value: 'users.manage' },
        });
        fireEvent.click(screen.getByRole('option', { name: 'Add "users.manage"' }));

        expect(screen.getByRole('status').textContent).toBe('users.manage');
    });
});

describe('splitList', () => {
    it('trims parts and drops empty ones', () => {
        expect(splitList(' a, b ,,c ')).toEqual(['a', 'b', 'c']);
    });
});
