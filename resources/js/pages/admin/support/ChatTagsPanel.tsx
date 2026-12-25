import { Plus, Trash2 } from 'lucide-react';

import { FieldError, TextField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { useT } from '@/lib/i18n';

import { Panel, type SettingsForm } from './SettingsSections';

/** The categories agents file chats under, for the desk's filter and the stats. */
export function ChatTagsPanel({ form, editable }: { form: SettingsForm; editable: boolean }) {
    const t = useT();
    const errors = form.errors as Record<string, string | undefined>;
    const tags = form.data.tags;
    return (
        <Panel title={t('Chat categories')}>
            <div className="space-y-3">
                {tags.map((tag, index) => (
                    <div key={index} className="flex items-start gap-2">
                        <TextField
                            id={`support_tag_${index}`}
                            label={t('Name')}
                            disabled={!editable}
                            value={tag}
                            maxLength={30}
                            onChange={(e) =>
                                form.setData(
                                    'tags',
                                    tags.map((v, i) => (i === index ? e.target.value : v)),
                                )
                            }
                            error={errors[`tags.${index}`]}
                        />
                        {editable ? (
                            <Button
                                type="button"
                                variant="ghost"
                                size="icon"
                                className="mt-6"
                                aria-label={t('Remove')}
                                onClick={() =>
                                    form.setData(
                                        'tags',
                                        tags.filter((_, i) => i !== index),
                                    )
                                }
                            >
                                <Trash2 />
                            </Button>
                        ) : null}
                    </div>
                ))}
                <FieldError message={form.errors.tags} />
                {editable ? (
                    <Button type="button" variant="outline" onClick={() => form.setData('tags', [...tags, ''])}>
                        <Plus />
                        {t('Add category')}
                    </Button>
                ) : null}
            </div>
        </Panel>
    );
}
