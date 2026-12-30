import { Eye, EyeOff } from 'lucide-react';
import type { ComponentProps, ReactNode } from 'react';
import { useState } from 'react';

import { Combobox, MultiCombobox } from '@/components/combobox';
import { DatePicker, DateTimePicker } from '@/components/date-picker';
import { FileUpload } from '@/components/file-upload';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Switch } from '@/components/ui/switch';
import { Textarea } from '@/components/ui/textarea';
import { useT } from '@/lib/i18n';
import { cn } from '@/lib/utils';

/** Shows a validation message from the server, translated. */
export function FieldError({ message }: { message?: string | null }) {
    const t = useT();
    return message ? (
        <p role="alert" className="text-sm text-red-600 dark:text-red-400">
            {t(message)}
        </p>
    ) : null;
}

type FieldProps = { id: string; label: string; error?: string; hint?: string };

export function TextField({
    id,
    label,
    labelAction,
    error,
    hint,
    ...props
}: ComponentProps<typeof Input> & FieldProps & { labelAction?: ReactNode }) {
    return (
        <div className="space-y-2">
            <div className="flex items-center justify-between gap-2">
                <Label htmlFor={id}>{label}</Label>
                {labelAction}
            </div>
            <Input id={id} aria-invalid={Boolean(error)} {...props} />
            {hint ? <p className="text-xs text-zinc-500 dark:text-zinc-400">{hint}</p> : null}
            <FieldError message={error} />
        </div>
    );
}

export function PasswordField({
    id,
    label,
    error,
    hint,
    saved,
    className,
    placeholder,
    value,
    ...props
}: Omit<ComponentProps<typeof Input>, 'type'> & FieldProps & { saved?: boolean }) {
    const t = useT();
    const [visible, setVisible] = useState(false);
    const empty = value == null || String(value) === '';

    return (
        <div className="space-y-2">
            <div className="flex items-center gap-2">
                <Label htmlFor={id}>{label}</Label>
                {saved === true ? (
                    <span className="rounded-md bg-emerald-50 px-1.5 py-0.5 text-xs font-medium text-emerald-700 dark:bg-emerald-950 dark:text-emerald-300">
                        {t('Set')}
                    </span>
                ) : saved === false ? (
                    <span className="rounded-md bg-zinc-100 px-1.5 py-0.5 text-xs font-medium text-zinc-500 dark:bg-zinc-800 dark:text-zinc-400">
                        {t('Not set')}
                    </span>
                ) : null}
            </div>
            <div className="relative">
                <Input
                    id={id}
                    type={visible ? 'text' : 'password'}
                    aria-invalid={Boolean(error)}
                    className={cn('pr-10', className)}
                    value={value}
                    placeholder={saved && empty ? '••••••••' : placeholder}
                    {...props}
                />
                <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    className="absolute top-1/2 right-0.5 h-8 w-8 -translate-y-1/2 text-zinc-500 hover:bg-transparent hover:text-zinc-900 dark:hover:text-zinc-100"
                    onClick={() => setVisible((current) => !current)}
                    aria-label={visible ? t('Hide password') : t('Show password')}
                    title={visible ? t('Hide password') : t('Show password')}
                >
                    {visible ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
                </Button>
            </div>
            {hint ? <p className="text-xs text-zinc-500 dark:text-zinc-400">{hint}</p> : null}
            <FieldError message={error} />
        </div>
    );
}

/** `time` picks a time of day too: the value is then `YYYY-MM-DDTHH:mm`. */
export function DateField({
    id,
    label,
    error,
    hint,
    value,
    onChange,
    disabled,
    required,
    time,
    placeholder,
}: FieldProps & {
    time?: boolean;
    placeholder?: string;
    value: string;
    onChange: (value: string) => void;
    disabled?: boolean;
    required?: boolean;
}) {
    const Picker = time ? DateTimePicker : DatePicker;
    return (
        <div className="space-y-2">
            <Label htmlFor={id}>{label}</Label>
            <Picker
                id={id}
                placeholder={placeholder}
                value={value}
                onChange={onChange}
                disabled={disabled}
                required={required}
                aria-invalid={Boolean(error)}
            />
            {hint ? <p className="text-xs text-zinc-500 dark:text-zinc-400">{hint}</p> : null}
            <FieldError message={error} />
        </div>
    );
}

export function TextareaField({ id, label, error, hint, ...props }: ComponentProps<typeof Textarea> & FieldProps) {
    return (
        <div className="space-y-2">
            <Label htmlFor={id}>{label}</Label>
            <Textarea id={id} aria-invalid={Boolean(error)} {...props} />
            {hint ? <p className="text-xs text-zinc-500 dark:text-zinc-400">{hint}</p> : null}
            <FieldError message={error} />
        </div>
    );
}

export function SelectField({
    id,
    label,
    labelAction,
    error,
    hint,
    value,
    onChange,
    options,
    placeholder,
    disabled,
    allowEmpty,
    emptyLabel,
}: FieldProps & {
    value: string;
    onChange: (value: string) => void;
    options: { value: string; label: ReactNode }[];
    placeholder?: string;
    disabled?: boolean;
    allowEmpty?: boolean;
    /** Label for the empty choice when allowEmpty is set (default: All). */
    emptyLabel?: string;
    /** Optional control beside the label (e.g. external docs link). */
    labelAction?: ReactNode;
}) {
    const t = useT();
    // Radix forbids empty SelectItem values; map "" through a sentinel.
    const emptyValue = '__empty__';
    const selected = value === '' && allowEmpty ? emptyValue : value || undefined;
    return (
        // gap, not space-y: inside a form Radix adds a hidden select after the trigger,
        // and space-y would give the trigger a bottom margin for it.
        <div className="relative flex flex-col gap-2">
            <div className="flex items-center justify-between gap-2">
                <Label htmlFor={id}>{label}</Label>
                {labelAction}
            </div>
            <Select
                value={selected}
                onValueChange={(next) => onChange(next === emptyValue ? '' : next)}
                disabled={disabled}
            >
                <SelectTrigger id={id} aria-invalid={Boolean(error)}>
                    <SelectValue placeholder={placeholder ?? t('Select...')} />
                </SelectTrigger>
                <SelectContent>
                    {allowEmpty ? <SelectItem value={emptyValue}>{emptyLabel ?? t('All')}</SelectItem> : null}
                    {options
                        .filter((option) => option.value !== '')
                        .map((option) => (
                            <SelectItem key={option.value} value={option.value}>
                                {option.label}
                            </SelectItem>
                        ))}
                </SelectContent>
            </Select>
            {hint ? <p className="text-xs text-zinc-500 dark:text-zinc-400">{hint}</p> : null}
            <FieldError message={error} />
        </div>
    );
}

export function SwitchField({
    id,
    label,
    description,
    checked,
    onCheckedChange,
    disabled,
}: {
    id: string;
    label: string;
    description?: string;
    checked: boolean;
    onCheckedChange: (checked: boolean) => void;
    disabled?: boolean;
}) {
    return (
        <div className="flex items-center justify-between gap-4 rounded-md border border-zinc-200 px-3 py-2 dark:border-zinc-800">
            <div className="min-w-0 space-y-0.5">
                <Label htmlFor={id}>{label}</Label>
                {description ? <p className="text-xs text-zinc-500">{description}</p> : null}
            </div>
            <Switch id={id} checked={checked} onCheckedChange={onCheckedChange} disabled={disabled} />
        </div>
    );
}

/** Short exclusive choices (≈2–4). Prefer SelectField for longer option lists. */
export function RadioField({
    id,
    label,
    error,
    hint,
    value,
    onChange,
    options,
    disabled,
}: FieldProps & {
    value: string;
    onChange: (value: string) => void;
    options: { value: string; label: ReactNode }[];
    disabled?: boolean;
}) {
    return (
        <fieldset className="space-y-2">
            <legend id={id} className="text-sm font-medium leading-none">
                {label}
            </legend>
            <RadioGroup
                value={value}
                onValueChange={onChange}
                disabled={disabled}
                className="gap-2"
                aria-labelledby={id}
            >
                {options.map((option) => {
                    const itemId = `${id}-${option.value}`;
                    return (
                        <label
                            key={option.value}
                            htmlFor={itemId}
                            className="flex min-w-0 items-center gap-2 text-sm text-zinc-700 dark:text-zinc-300"
                        >
                            <RadioGroupItem id={itemId} value={option.value} className="shrink-0" />
                            <span className="min-w-0 truncate">{option.label}</span>
                        </label>
                    );
                })}
            </RadioGroup>
            {hint ? <p className="text-xs text-zinc-500 dark:text-zinc-400">{hint}</p> : null}
            <FieldError message={error} />
        </fieldset>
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
            {options.map(({ id, name }) => {
                const checked = selected.includes(id);
                return (
                    <label key={id} className="flex items-center gap-2 text-sm text-zinc-700 dark:text-zinc-300">
                        <Checkbox
                            checked={checked}
                            onCheckedChange={(next) =>
                                onChange(next === true ? [...selected, id] : selected.filter((item) => item !== id))
                            }
                        />
                        {name}
                    </label>
                );
            })}
            <FieldError message={error} />
        </fieldset>
    );
}

export function ComboboxField({
    id,
    label,
    error,
    hint,
    className,
    ...props
}: FieldProps &
    Omit<ComponentProps<typeof Combobox>, 'id' | 'invalid' | 'className'> & {
        className?: string;
    }) {
    return (
        <div className={cn('space-y-2', className)}>
            <Label htmlFor={id}>{label}</Label>
            <Combobox id={id} invalid={Boolean(error)} {...props} />
            {hint ? <p className="text-xs text-zinc-500 dark:text-zinc-400">{hint}</p> : null}
            <FieldError message={error} />
        </div>
    );
}

export function MultiComboboxField({
    id,
    label,
    error,
    hint,
    className,
    ...props
}: FieldProps &
    Omit<ComponentProps<typeof MultiCombobox>, 'id' | 'invalid' | 'className'> & {
        className?: string;
    }) {
    return (
        <div className={cn('space-y-2', className)}>
            <Label htmlFor={id}>{label}</Label>
            <MultiCombobox id={id} invalid={Boolean(error)} {...props} />
            {hint ? <p className="text-xs text-zinc-500 dark:text-zinc-400">{hint}</p> : null}
            <FieldError message={error} />
        </div>
    );
}

export function FileField({
    id,
    label,
    error,
    hint,
    buttonLabel,
    children,
    ...props
}: FieldProps &
    Omit<ComponentProps<typeof FileUpload>, 'id' | 'label' | 'hint'> & {
        buttonLabel?: string;
        children?: ReactNode;
    }) {
    const upload = <FileUpload id={id} label={buttonLabel} {...props} />;
    return (
        <div className="space-y-2">
            <Label htmlFor={id}>{label}</Label>
            {children ? (
                <div className="flex flex-wrap items-center gap-3">
                    {children}
                    {upload}
                </div>
            ) : (
                upload
            )}
            {hint ? <p className="text-xs text-zinc-500 dark:text-zinc-400">{hint}</p> : null}
            <FieldError message={error} />
        </div>
    );
}
