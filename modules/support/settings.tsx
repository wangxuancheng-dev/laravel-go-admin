import { useForm } from '@inertiajs/react';
import { Plus, Trash2 } from 'lucide-react';
import { useEffect, useState, type FormEvent } from 'react';

import { CopyableSnippet } from '@/components/copy-button';
import { FieldError, MultiComboboxField, PasswordField, SelectField, TextField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useT } from '@/lib/i18n';
import { useBase, useCan } from '@/lib/utils';

type Link = { name: string; url: string };

type SupportSettings = {
    mode: string;
    strategy: string;
    links: Link[];
    ai_provider: string;
    ai_model: string;
    ai_base_url: string;
    has_ai_key: boolean;
    agents: number[];
};

type Account = { id: number; name: string; email: string };

export default function SupportSettingsForm({
    support,
    providers,
    widget_url,
    accounts,
}: {
    support: SupportSettings;
    providers: string[];
    widget_url: string;
    accounts: Account[];
}) {
    const t = useT();
    const base = useBase();
    const editable = useCan()('settings.manage');
    const [hasKey, setHasKey] = useState(support.has_ai_key);
    const form = useForm({
        mode: support.mode,
        strategy: support.strategy,
        links: support.links,
        ai_provider: support.ai_provider,
        ai_model: support.ai_model,
        ai_base_url: support.ai_base_url,
        ai_key: '',
        agents: support.agents,
    });
    const errors = form.errors as Record<string, string | undefined>;
    // The server forgets the key when the provider or its base URL changes.
    const keySaved =
        hasKey &&
        form.data.ai_provider === support.ai_provider &&
        (form.data.ai_provider !== 'openai_compatible' || form.data.ai_base_url === support.ai_base_url);

    useEffect(() => {
        setHasKey(support.has_ai_key);
    }, [support.has_ai_key]);

    function setLink(index: number, link: Partial<Link>) {
        form.setData(
            'links',
            form.data.links.map((l, i) => (i === index ? { ...l, ...link } : l)),
        );
    }

    function submit(event: FormEvent) {
        event.preventDefault();
        if (!editable) return;
        form.put(`${base}/settings/support`, {
            preserveScroll: true,
            onSuccess: () => {
                if (form.data.ai_key.trim() !== '') setHasKey(true);
                form.setData('ai_key', '');
                form.setDefaults();
            },
        });
    }

    return (
        <form className="mt-6 space-y-6" autoComplete="off" onSubmit={submit}>
            <Card>
                <CardHeader>
                    <CardTitle>{t('Support chat')}</CardTitle>
                </CardHeader>
                <CardContent className="max-w-xl space-y-4">
                    <SelectField
                        id="support_mode"
                        label={t('Visitors at /support')}
                        disabled={!editable}
                        value={form.data.mode}
                        onChange={(value) => form.setData('mode', value)}
                        options={[
                            { value: 'off', label: t('Off') },
                            { value: 'own', label: t('Chat with our agents') },
                            { value: 'links', label: t('Go to a support link') },
                        ]}
                        error={form.errors.mode}
                    />
                    <SelectField
                        id="support_strategy"
                        label={t('Who takes each chat')}
                        hint={t('Among online agents, or among the links.')}
                        disabled={!editable}
                        value={form.data.strategy}
                        onChange={(value) => form.setData('strategy', value)}
                        options={[
                            { value: 'random', label: t('At random') },
                            { value: 'sequence', label: t('In turn') },
                        ]}
                        error={form.errors.strategy}
                    />
                    {form.data.mode === 'own' ? (
                        <MultiComboboxField
                            id="support_agents"
                            label={t('Agent accounts')}
                            hint={t('New chats go to these accounts while their desk is open.')}
                            disabled={!editable}
                            options={accounts.map((a) => ({ value: String(a.id), label: a.name, hint: a.email }))}
                            value={form.data.agents.map(String)}
                            onChange={(values) => form.setData('agents', values.map(Number))}
                            error={form.errors.agents}
                        />
                    ) : null}
                    {form.data.mode === 'links' ? (
                        <div className="space-y-3 border-t border-zinc-200 pt-4 dark:border-zinc-800">
                            <p className="text-sm font-medium">{t('Support links')}</p>
                            {form.data.links.map((link, index) => (
                                <div key={index} className="flex items-start gap-2">
                                    <TextField
                                        id={`support_link_name_${index}`}
                                        label={t('Name')}
                                        disabled={!editable}
                                        value={link.name}
                                        onChange={(e) => setLink(index, { name: e.target.value })}
                                        error={errors[`links.${index}.name`]}
                                    />
                                    <TextField
                                        id={`support_link_url_${index}`}
                                        label={t('URL')}
                                        placeholder="https://"
                                        disabled={!editable}
                                        value={link.url}
                                        onChange={(e) => setLink(index, { url: e.target.value })}
                                        error={errors[`links.${index}.url`]}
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
                                                    'links',
                                                    form.data.links.filter((_, i) => i !== index),
                                                )
                                            }
                                        >
                                            <Trash2 />
                                        </Button>
                                    ) : null}
                                </div>
                            ))}
                            <FieldError message={form.errors.links} />
                            {editable ? (
                                <Button
                                    type="button"
                                    variant="outline"
                                    onClick={() => form.setData('links', [...form.data.links, { name: '', url: '' }])}
                                >
                                    <Plus />
                                    {t('Add link')}
                                </Button>
                            ) : null}
                        </div>
                    ) : null}
                    {support.mode !== 'off' ? (
                        <div className="space-y-1">
                            <p className="text-sm font-medium">{t('Chat button for your website')}</p>
                            <CopyableSnippet
                                className="max-w-xl"
                                value={`<script src="${widget_url}" async></script>`}
                            />
                        </div>
                    ) : null}
                </CardContent>
            </Card>
            <Card>
                <CardHeader>
                    <CardTitle>{t('Translation')}</CardTitle>
                </CardHeader>
                <CardContent className="max-w-xl space-y-4">
                    <SelectField
                        id="support_ai_provider"
                        label={t('AI provider')}
                        hint={t('Translates chats between the visitor’s and the agent’s languages.')}
                        disabled={!editable}
                        value={form.data.ai_provider}
                        allowEmpty
                        emptyLabel={t('Off')}
                        onChange={(value) => form.setData('ai_provider', value)}
                        options={[
                            { value: 'anthropic', label: 'Anthropic (Claude)' },
                            { value: 'openai', label: 'OpenAI' },
                            { value: 'gemini', label: 'Google Gemini' },
                            { value: 'openai_compatible', label: t('OpenAI-compatible (DeepSeek, Qwen, …)') },
                        ].filter((o) => providers.includes(o.value))}
                        error={form.errors.ai_provider}
                    />
                    {form.data.ai_provider !== '' ? (
                        <>
                            {form.data.ai_provider === 'openai_compatible' ? (
                                <TextField
                                    id="support_ai_base_url"
                                    label={t('Base URL')}
                                    placeholder="https://api.deepseek.com/v1"
                                    disabled={!editable}
                                    value={form.data.ai_base_url}
                                    onChange={(e) => form.setData('ai_base_url', e.target.value)}
                                    error={form.errors.ai_base_url}
                                />
                            ) : null}
                            <TextField
                                id="support_ai_model"
                                label={t('Model')}
                                hint={t('Leave empty for the provider’s default model.')}
                                disabled={!editable}
                                value={form.data.ai_model}
                                onChange={(e) => form.setData('ai_model', e.target.value)}
                                error={form.errors.ai_model}
                            />
                            <PasswordField
                                id="support_ai_key"
                                label={t('API key')}
                                autoComplete="new-password"
                                saved={keySaved}
                                hint={keySaved ? t('Set. Leave empty to keep it.') : undefined}
                                disabled={!editable}
                                value={form.data.ai_key}
                                onChange={(e) => form.setData('ai_key', e.target.value)}
                                error={form.errors.ai_key}
                            />
                        </>
                    ) : null}
                </CardContent>
            </Card>
            {editable ? (
                <Button disabled={form.processing}>{form.processing ? t('Saving...') : t('Save')}</Button>
            ) : null}
        </form>
    );
}
