import type { ComponentProps } from 'react';

import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Textarea } from '@/components/ui/textarea';
import { useT } from '@/lib/i18n';

/** Shows a validation message from the server, translated. */
export function FieldError({ message }: { message?: string }) {
    const t = useT();
    return message ? (
        <p role="alert" className="text-sm text-red-600">
            {t(message)}
        </p>
    ) : null;
}

type FieldProps = { id: string; label: string; error?: string; hint?: string };

export function TextField({ id, label, error, hint, ...props }: ComponentProps<typeof Input> & FieldProps) {
    return (
        <div className="space-y-2">
            <Label htmlFor={id}>{label}</Label>
            <Input id={id} aria-invalid={Boolean(error)} {...props} />
            {hint ? <p className="text-xs text-zinc-500">{hint}</p> : null}
            <FieldError message={error} />
        </div>
    );
}

export function TextareaField({ id, label, error, ...props }: ComponentProps<typeof Textarea> & FieldProps) {
    return (
        <div className="space-y-2">
            <Label htmlFor={id}>{label}</Label>
            <Textarea id={id} aria-invalid={Boolean(error)} {...props} />
            <FieldError message={error} />
        </div>
    );
}

export function IdCheckboxes({
    label,
    options,
    selected,
    onChange,
    error,
}: {
    label: string;
    options: { id: number; name: string }[];
    selected: number[];
    onChange: (ids: number[]) => void;
    error?: string;
}) {
    return (
        <fieldset className="space-y-2">
            <legend className="text-sm font-medium">{label}</legend>
            {options.map(({ id, name }) => (
                <label key={id} className="flex items-center gap-2 text-sm text-zinc-700">
                    <input
                        type="checkbox"
                        checked={selected.includes(id)}
                        onChange={(e) =>
                            onChange(e.target.checked ? [...selected, id] : selected.filter((item) => item !== id))
                        }
                    />
                    {name}
                </label>
            ))}
            <FieldError message={error} />
        </fieldset>
    );
}
