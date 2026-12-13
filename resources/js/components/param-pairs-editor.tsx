import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { useT } from '@/lib/i18n';

export type ParamPair = { key: string; value: string };

/** Dynamic key/value rows for payment credential/product extras. */
export function ParamPairsEditor({
    id,
    label,
    value,
    onChange,
    disabled,
}: {
    id: string;
    label: string;
    value: ParamPair[];
    onChange: (next: ParamPair[]) => void;
    disabled?: boolean;
}) {
    const t = useT();
    const rows = value.length > 0 ? value : [{ key: '', value: '' }];

    function update(index: number, patch: Partial<ParamPair>) {
        const next = rows.map((row, i) => (i === index ? { ...row, ...patch } : row));
        onChange(next);
    }

    function add() {
        onChange([...rows, { key: '', value: '' }]);
    }

    function remove(index: number) {
        const next = rows.filter((_, i) => i !== index);
        onChange(next.length ? next : [{ key: '', value: '' }]);
    }

    return (
        <div className="space-y-2 sm:col-span-2">
            <Label htmlFor={`${id}-0-key`}>{label}</Label>
            <div className="space-y-2">
                {rows.map((row, index) => (
                    <div key={`${id}-${index}`} className="flex flex-wrap gap-2">
                        <Input
                            id={`${id}-${index}-key`}
                            className="min-w-40 flex-1 font-mono text-xs"
                            placeholder={t('Key')}
                            name={`${id}-${index}-key`}
                            autoComplete="off"
                            value={row.key}
                            disabled={disabled}
                            onChange={(e) => update(index, { key: e.target.value })}
                        />
                        <Input
                            id={`${id}-${index}-value`}
                            className="min-w-40 flex-1"
                            placeholder={t('Value')}
                            name={`${id}-${index}-value`}
                            autoComplete="off"
                            value={row.value}
                            disabled={disabled}
                            onChange={(e) => update(index, { value: e.target.value })}
                        />
                        <Button
                            type="button"
                            variant="outline"
                            size="sm"
                            disabled={disabled}
                            onClick={() => remove(index)}
                        >
                            {t('Remove')}
                        </Button>
                    </div>
                ))}
            </div>
            <Button type="button" variant="outline" size="sm" disabled={disabled} onClick={add}>
                {t('Add parameter')}
            </Button>
        </div>
    );
}
