import { useForm } from '@inertiajs/react';
import { Plus, Trash2 } from 'lucide-react';
import { useEffect, useState, type FormEvent } from 'react';

import { CopyableSnippet } from '@/components/copy-button';
import {
    FieldError,
    IdCheckboxes,
    MultiComboboxField,
    PasswordField,
    SelectField,
    SwitchField,
    TextareaField,
    TextField,
} from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useT } from '@/lib/i18n';
import { useBase, useCan } from '@/lib/utils';

import { BlockedVisitors, type Block } from './blocked-visitors';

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
    capacity: number;
    idle_minutes: number;
    reassign_minutes: number;
    welcome: string;
    greeting: string;
    file_days: number;
    hours: { enabled: boolean; days: number[] | null; start: string; end: string };
};

type Account = { id: number; name: string; email: string };

export default function SupportSettingsForm({
    support,
    providers,
    widget_url,
    accounts,
    translation,
    max_agents,
    blocks,
}: {
    support: SupportSettings;
    providers: string[];
    widget_url: string;
    accounts: Account[];
    /** Whether the plan includes AI translation. */
    translation: boolean;
    /** How many agents the plan allows; 0 for no limit. */
    max_agents: number;
    blocks: Block[];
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
        capacity: support.capacity,
        idle_minutes: support.idle_minutes,
        reassign_minutes: support.reassign_minutes,
        welcome: support.welcome,
        greeting: support.greeting,
        file_days: support.file_days,
        hours: { ...support.hours, days: support.hours.days ?? [] },
    });
    const hours = form.data.hours;
    const setHours = (next: Partial<typeof hours>) => form.setData('hours', { ...hours, ...next });
    const days = [t('Monday'), t('Tuesday'), t('Wednesday'), t('Thursday'), t('Friday'), t('Saturday'), t('Sunday')];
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

    // Agents are picked by load or in turn, links at random or in turn.
    function setMode(mode: string) {
        const strategies = mode === 'links' ? ['random', 'sequence'] : ['least', 'sequence'];
        form.setData((data) => ({
            ...data,
            mode,
            strategy: strategies.includes(data.strategy) ? data.strategy : strategies[0],
        }));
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
        <div className="mt-6 space-y-6">
            <form className="space-y-6" autoComplete="off" onSubmit={submit}>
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
                            onChange={setMode}
                            options={[
                                { value: 'off', label: t('Off') },
                                { value: 'own', label: t('Chat with our agents') },
                                { value: 'links', label: t('Go to a support link') },
                            ]}
                            error={form.errors.mode}
                        />
                        {form.data.mode === 'links' ? (
                            <>
                                <SelectField
                                    id="support_strategy"
                                    label={t('Which link each visitor gets')}
                                    disabled={!editable}
                                    value={form.data.strategy}
                                    onChange={(value) => form.setData('strategy', value)}
                                    options={[
                                        { value: 'random', label: t('At random') },
                                        { value: 'sequence', label: t('In turn') },
                                    ]}
                                    error={form.errors.strategy}
                                />
                                <div className="space-y-3">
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
                                            onClick={() =>
                                                form.setData('links', [...form.data.links, { name: '', url: '' }])
                                            }
                                        >
                                            <Plus />
                                            {t('Add link')}
                                        </Button>
                                    ) : null}
                                </div>
                            </>
                        ) : null}
                    </CardContent>
                </Card>
                {form.data.mode === 'own' ? (
                    <Card>
                        <CardHeader>
                            <CardTitle>{t('Agents and assignment')}</CardTitle>
                        </CardHeader>
                        <CardContent className="max-w-xl space-y-4">
                            <MultiComboboxField
                                id="support_agents"
                                label={t('Agent accounts')}
                                hint={
                                    max_agents > 0
                                        ? t(
                                              'Only these accounts are given chats, while their desk is open. Your plan allows {count}.',
                                              { count: max_agents },
                                          )
                                        : t('Only these accounts are given chats, while their desk is open.')
                                }
                                disabled={!editable}
                                options={accounts.map((a) => ({ value: String(a.id), label: a.name, hint: a.email }))}
                                value={form.data.agents.map(String)}
                                onChange={(values) => form.setData('agents', values.map(Number))}
                                error={form.errors.agents}
                            />
                            <SelectField
                                id="support_strategy"
                                label={t('Who gets each new chat')}
                                disabled={!editable}
                                value={form.data.strategy}
                                onChange={(value) => form.setData('strategy', value)}
                                options={[
                                    { value: 'least', label: t('The agent with the fewest open chats') },
                                    { value: 'sequence', label: t('Each agent in turn') },
                                ]}
                                error={form.errors.strategy}
                            />
                            <div className="grid gap-4 sm:grid-cols-2">
                                <TextField
                                    id="support_capacity"
                                    type="number"
                                    min={0}
                                    max={100}
                                    label={t('Chats per agent')}
                                    hint={t('0 for no limit.')}
                                    disabled={!editable}
                                    value={String(form.data.capacity)}
                                    onChange={(e) => form.setData('capacity', Number(e.target.value))}
                                    error={form.errors.capacity}
                                />
                                <TextField
                                    id="support_idle_minutes"
                                    type="number"
                                    min={0}
                                    max={10080}
                                    label={t('End idle chats after (minutes)')}
                                    hint={t('0 to keep them open.')}
                                    disabled={!editable}
                                    value={String(form.data.idle_minutes)}
                                    onChange={(e) => form.setData('idle_minutes', Number(e.target.value))}
                                    error={form.errors.idle_minutes}
                                />
                                <TextField
                                    id="support_reassign_minutes"
                                    type="number"
                                    min={0}
                                    max={1440}
                                    label={t('Hand unanswered chats on after (minutes)')}
                                    hint={t('To another agent taking chats. 0 to keep them with their agent.')}
                                    disabled={!editable}
                                    value={String(form.data.reassign_minutes)}
                                    onChange={(e) => form.setData('reassign_minutes', Number(e.target.value))}
                                    error={form.errors.reassign_minutes}
                                />
                                <TextField
                                    id="support_file_days"
                                    type="number"
                                    min={0}
                                    max={3650}
                                    label={t('Delete chat files after (days)')}
                                    hint={t('Counted from when the chat ended. 0 to keep them.')}
                                    disabled={!editable}
                                    value={String(form.data.file_days)}
                                    onChange={(e) => form.setData('file_days', Number(e.target.value))}
                                    error={form.errors.file_days}
                                />
                            </div>
                            <TextareaField
                                id="support_welcome"
                                label={t('Welcome message')}
                                hint={t('Sent as soon as a chat starts. Leave empty to send none.')}
                                rows={2}
                                maxLength={500}
                                disabled={!editable}
                                value={form.data.welcome}
                                onChange={(e) => form.setData('welcome', e.target.value)}
                                error={form.errors.welcome}
                            />
                            <TextareaField
                                id="support_greeting"
                                label={t('Agent greeting')}
                                hint={t("Sent when an agent joins; :name is the agent's name.")}
                                placeholder={t("Hi, I'm :name. How can I help?")}
                                rows={2}
                                maxLength={500}
                                disabled={!editable}
                                value={form.data.greeting}
                                onChange={(e) => form.setData('greeting', e.target.value)}
                                error={form.errors.greeting}
                            />
                        </CardContent>
                    </Card>
                ) : null}
                {form.data.mode === 'own' ? (
                    <Card>
                        <CardHeader>
                            <CardTitle>{t('Business hours')}</CardTitle>
                        </CardHeader>
                        <CardContent className="max-w-xl space-y-4">
                            <SwitchField
                                id="support_hours"
                                label={t('Only answer during business hours')}
                                description={t(
                                    "Outside them chats queue for the next agent and visitors are told you're away.",
                                )}
                                disabled={!editable}
                                checked={hours.enabled}
                                onCheckedChange={(enabled) => setHours({ enabled })}
                            />
                            {hours.enabled ? (
                                <>
                                    <IdCheckboxes
                                        label={t('Days')}
                                        options={days.map((name, i) => ({ id: i + 1, name }))}
                                        selected={hours.days ?? []}
                                        onChange={(next) => setHours({ days: next.toSorted((a, b) => a - b) })}
                                        error={errors['hours.days']}
                                    />
                                    <div className="grid gap-4 sm:grid-cols-2">
                                        <TextField
                                            id="support_hours_start"
                                            type="time"
                                            label={t('Opens')}
                                            hint={t('In the workspace time zone.')}
                                            disabled={!editable}
                                            value={hours.start}
                                            onChange={(e) => setHours({ start: e.target.value })}
                                            error={errors['hours.start']}
                                        />
                                        <TextField
                                            id="support_hours_end"
                                            type="time"
                                            label={t('Closes')}
                                            hint={t('Before the opening time for hours past midnight.')}
                                            disabled={!editable}
                                            value={hours.end}
                                            onChange={(e) => setHours({ end: e.target.value })}
                                            error={errors['hours.end']}
                                        />
                                    </div>
                                </>
                            ) : null}
                        </CardContent>
                    </Card>
                ) : null}
                {form.data.mode === 'own' && translation ? (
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
                ) : null}
                {support.mode !== 'off' ? (
                    <Card>
                        <CardHeader>
                            <CardTitle>{t('Chat button for your website')}</CardTitle>
                        </CardHeader>
                        <CardContent className="max-w-xl">
                            <CopyableSnippet value={`<script src="${widget_url}" async></script>`} />
                        </CardContent>
                    </Card>
                ) : null}
                {editable ? (
                    <Button disabled={form.processing}>{form.processing ? t('Saving...') : t('Save')}</Button>
                ) : null}
            </form>
            <BlockedVisitors blocks={blocks} editable={editable} />
        </div>
    );
}
