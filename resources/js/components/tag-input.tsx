import { MultiCombobox, type ComboboxOption } from '@/components/combobox';

type TagInputProps = {
    id?: string;
    value: string[];
    onChange: (value: string[]) => void;
    options?: ComboboxOption[];
    placeholder?: string;
    disabled?: boolean;
    invalid?: boolean;
    className?: string;
};

/** Chip input for free-form or suggested tags (creatable MultiCombobox). */
export function TagInput({ options = [], ...props }: TagInputProps) {
    return <MultiCombobox {...props} options={options} creatable />;
}
