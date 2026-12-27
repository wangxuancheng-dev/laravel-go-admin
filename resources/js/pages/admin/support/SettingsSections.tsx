import { router, type InertiaFormProps } from '@inertiajs/react';
import { Plus, Trash2 } from 'lucide-react';
import type { ReactNode } from 'react';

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
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Switch } from '@/components/ui/switch';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { cn, useBase } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';

import type { TranslationProblem } from './desk';
import { BlockedVisitors, type Block } from './BlockedVisitors';

type Link = { name: string; url: string; offline?: boolean };

export type SupportSettings = {
    mode: string;
    strategy: string;
    links: Link[];
    ai_provider: string;
    ai_visitors: boolean;
    ai_replies: boolean;
    ai_model: string;
    ai_base_url: string;
    ai_key_id: string;
    has_ai_key: boolean;
    agents: number[];
    capacity: number;
    idle_minutes: number;
    reassign_minutes: number;
    welcome: string;
    greeting: string;
    file_days: number;
    chat_days: number;
    tags: string[];
    recall_minutes: number;
    edit_minutes: number;
    hours: { enabled: boolean; days: number[] | null; start: string; end: string };
};

export type SettingsData = Omit<SupportSettings, 'has_ai_key' | 'hours'> & {
    ai_key: string;
    hours: { enabled: boolean; days: number[]; start: string; end: string };
};

export type SettingsForm = InertiaFormProps<SettingsData>;

export type Account = { id: number; name: string; email: string };

type Props = { form: SettingsForm; editable: boolean };

export function Panel({ title, children }: { title: string; children: ReactNode }) {
    return (
        <Card>
            <CardHeader>
                <CardTitle className="text-base">{title}</CardTitle>
            </CardHeader>
            <CardContent className="space-y-5">{children}</CardContent>
        </Card>
    );
}

type Choice = { value: string; label: string; description: string };

/** One of a few options, each a card saying what it does. */
function RadioCards({
    label,
    value,
    options,
    disabled,
    error,
    onChange,
}: {
    label: string;
    value: string;
    options: Choice[];
    disabled: boolean;
    error?: string;
    onChange: (value: string) => void;
}) {
    return (
        <div className="space-y-2">
            <p className="text-sm font-medium">{label}</p>
            <div role="radiogroup" aria-label={label} className="grid gap-2 sm:grid-cols-3">
                {options.map((o) => (
                    <button
                        key={o.value}
                        type="button"
                        role="radio"
                        aria-checked={value === o.value}
                        disabled={disabled}
                        onClick={() => onChange(o.value)}
                        className={cn(
                            'rounded-lg border p-3 text-left text-sm transition-colors disabled:cursor-not-allowed disabled:opacity-60',
                            value === o.value
                                ? 'border-zinc-900 ring-1 ring-zinc-900 dark:border-zinc-100 dark:ring-zinc-100'
                                : 'border-zinc-200 hover:border-zinc-400 dark:border-zinc-800 dark:hover:border-zinc-600',
                        )}
                    >
                        <span className="block font-medium">{o.label}</span>
                        <span className="mt-1 block text-xs text-zinc-500 dark:text-zinc-400">{o.description}</span>
                    </button>
                ))}
            </div>
            <FieldError message={error} />
        </div>
    );
}

/** A limit that is off at 0: a switch, and the number once it's on (starting at `start`). */
function ToggleNumber({
    id,
    label,
    description,
    unit,
    value,
    start,
    max,
    disabled,
    error,
    onChange,
}: {
    id: string;
    label: string;
    description: string;
    unit: string;
    value: number;
    start: number;
    max: number;
    disabled: boolean;
    error?: string;
    onChange: (value: number) => void;
}) {
    return (
        <div className="space-y-2">
            <SwitchField
                id={id}
                label={label}
                description={description}
                disabled={disabled}
                checked={value > 0}
                onCheckedChange={(on) => onChange(on ? start : 0)}
            />
            {value > 0 ? (
                <div className="flex items-center gap-2 pl-1">
                    <Input
                        id={`${id}_value`}
                        aria-label={label}
                        type="number"
                        min={1}
                        max={max}
                        className="w-28"
                        disabled={disabled}
                        value={String(value)}
                        onChange={(e) => onChange(Number(e.target.value))}
                    />
                    <span className="text-sm text-zinc-500 dark:text-zinc-400">{unit}</span>
                </div>
            ) : null}
            <FieldError message={error} />
        </div>
    );
}

/** Whether visitors chat with the agents or go to outside links, and who gets each chat. */
export function ReceptionSection({
    form,
    editable,
    accounts,
    maxAgents,
}: Props & { accounts: Account[]; maxAgents: number }) {
    const t = useT();
    const errors = form.errors as Record<string, string | undefined>;
    // Agents are picked by load, in turn or at random; links, which hold no chats, in turn or at random.
    function setMode(mode: string) {
        const allowed = mode === 'links' ? ['random', 'sequence'] : ['least', 'sequence', 'random'];
        form.setData((data) => ({
            ...data,
            mode,
            strategy: allowed.includes(data.strategy) ? data.strategy : allowed[0],
        }));
    }

    function setLink(index: number, link: Partial<Link>) {
        form.setData(
            'links',
            form.data.links.map((l, i) => (i === index ? { ...l, ...link } : l)),
        );
    }

    return (
        <>
            <Panel title={t('Support chat')}>
                <RadioCards
                    label={t('Visitors at /support')}
                    value={form.data.mode}
                    disabled={!editable}
                    error={form.errors.mode}
                    onChange={setMode}
                    options={[
                        { value: 'off', label: t('Off'), description: t('Visitors find no chat.') },
                        {
                            value: 'own',
                            label: t('Chat with our agents'),
                            description: t('Your agents answer on the desk.'),
                        },
                        {
                            value: 'links',
                            label: t('Go to a support link'),
                            description: t('Such as a WhatsApp or WeCom chat.'),
                        },
                    ]}
                />
            </Panel>
            {form.data.mode === 'links' ? (
                <Panel title={t('Support links')}>
                    <div className="space-y-3">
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
                                <div className="mt-6 flex h-9 shrink-0 items-center gap-2">
                                    <Switch
                                        id={`support_link_online_${index}`}
                                        disabled={!editable}
                                        checked={!link.offline}
                                        onCheckedChange={(on) => setLink(index, { offline: !on })}
                                    />
                                    <Label htmlFor={`support_link_online_${index}`} className="text-xs font-normal">
                                        {link.offline ? t('Offline') : t('Online')}
                                    </Label>
                                </div>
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
                                    form.setData('links', [...form.data.links, { name: '', url: '', offline: false }])
                                }
                            >
                                <Plus />
                                {t('Add link')}
                            </Button>
                        ) : null}
                    </div>
                    <RadioCards
                        label={t('Which link each visitor gets')}
                        value={form.data.strategy}
                        disabled={!editable}
                        error={form.errors.strategy}
                        onChange={(value) => form.setData('strategy', value)}
                        options={[
                            { value: 'random', label: t('At random'), description: t('Any link, by chance.') },
                            { value: 'sequence', label: t('In turn'), description: t('Each link after the last.') },
                        ]}
                    />
                </Panel>
            ) : null}
            {form.data.mode === 'own' ? (
                <Panel title={t('Agents and assignment')}>
                    <MultiComboboxField
                        id="support_agents"
                        label={t('Agent accounts')}
                        hint={
                            maxAgents > 0
                                ? t(
                                      'Only these accounts are given chats, while their desk is open. Your plan allows {count}.',
                                      { count: maxAgents },
                                  )
                                : t('Only these accounts are given chats, while their desk is open.')
                        }
                        disabled={!editable}
                        options={accounts.map((a) => ({ value: String(a.id), label: a.name, hint: a.email }))}
                        value={form.data.agents.map(String)}
                        onChange={(values) => form.setData('agents', values.map(Number))}
                        error={form.errors.agents}
                    />
                    <RadioCards
                        label={t('Who gets each new chat')}
                        value={form.data.strategy}
                        disabled={!editable}
                        error={form.errors.strategy}
                        onChange={(value) => form.setData('strategy', value)}
                        options={[
                            {
                                value: 'least',
                                label: t('Least busy'),
                                description: t('The agent with the fewest open chats.'),
                            },
                            { value: 'sequence', label: t('In turn'), description: t('Each agent after the last.') },
                            { value: 'random', label: t('At random'), description: t('Any agent taking chats.') },
                        ]}
                    />
                    <ToggleNumber
                        id="support_capacity"
                        label={t('Limit chats per agent')}
                        description={t('Past this, new chats wait in the queue.')}
                        unit={t('chats at once')}
                        value={form.data.capacity}
                        start={5}
                        max={100}
                        disabled={!editable}
                        error={form.errors.capacity}
                        onChange={(value) => form.setData('capacity', value)}
                    />
                </Panel>
            ) : null}
        </>
    );
}

/** What happens to chats left alone, and when agents answer. */
export function AutomationSection({ form, editable }: Props) {
    const t = useT();
    const errors = form.errors as Record<string, string | undefined>;
    const hours = form.data.hours;
    const setHours = (next: Partial<typeof hours>) => form.setData('hours', { ...hours, ...next });
    const days = [t('Monday'), t('Tuesday'), t('Wednesday'), t('Thursday'), t('Friday'), t('Saturday'), t('Sunday')];

    return (
        <>
            <Panel title={t('Automation')}>
                <ToggleNumber
                    id="support_idle_minutes"
                    label={t('End idle chats')}
                    description={t('When nobody has written for a while.')}
                    unit={t('minutes')}
                    value={form.data.idle_minutes}
                    start={30}
                    max={10080}
                    disabled={!editable}
                    error={form.errors.idle_minutes}
                    onChange={(value) => form.setData('idle_minutes', value)}
                />
                <ToggleNumber
                    id="support_reassign_minutes"
                    label={t('Hand on unanswered chats')}
                    description={t('To another agent taking chats, when the visitor has waited this long.')}
                    unit={t('minutes')}
                    value={form.data.reassign_minutes}
                    start={5}
                    max={1440}
                    disabled={!editable}
                    error={form.errors.reassign_minutes}
                    onChange={(value) => form.setData('reassign_minutes', value)}
                />
            </Panel>
            <Panel title={t('Business hours')}>
                <SwitchField
                    id="support_hours"
                    label={t('Only answer during business hours')}
                    description={t("Outside them chats queue for the next agent and visitors are told you're away.")}
                    disabled={!editable}
                    checked={hours.enabled}
                    onCheckedChange={(enabled) => setHours({ enabled })}
                />
                {hours.enabled ? (
                    <>
                        <IdCheckboxes
                            label={t('Days')}
                            options={days.map((name, i) => ({ id: i + 1, name }))}
                            selected={hours.days}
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
            </Panel>
        </>
    );
}

/** The lines sent for the agents: on every new chat, and as each agent joins. */
export function MessagesSection({ form, editable }: Props) {
    const t = useT();
    return (
        <>
            <Panel title={t('Automatic messages')}>
                <TextareaField
                    id="support_welcome"
                    label={t('Welcome message')}
                    hint={t('Sent as soon as a chat starts. Leave empty to send none.')}
                    rows={3}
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
                    rows={3}
                    maxLength={500}
                    disabled={!editable}
                    value={form.data.greeting}
                    onChange={(e) => form.setData('greeting', e.target.value)}
                    error={form.errors.greeting}
                />
            </Panel>
            <Panel title={t('Recalling and editing')}>
                <ToggleNumber
                    id="support_recall_minutes"
                    label={t('Allow recalling messages')}
                    description={t('Visitors and agents can take back a message they sent, for this long.')}
                    unit={t('minutes')}
                    value={form.data.recall_minutes}
                    start={2}
                    max={1440}
                    disabled={!editable}
                    error={form.errors.recall_minutes}
                    onChange={(value) => form.setData('recall_minutes', value)}
                />
                <ToggleNumber
                    id="support_edit_minutes"
                    label={t('Allow editing messages')}
                    description={t('Visitors and agents can change the words of a message they sent, for this long.')}
                    unit={t('minutes')}
                    value={form.data.edit_minutes}
                    start={5}
                    max={1440}
                    disabled={!editable}
                    error={form.errors.edit_minutes}
                    onChange={(value) => form.setData('edit_minutes', value)}
                />
            </Panel>
        </>
    );
}

/** The AI provider or translation service that translates between the visitor's and the agent's languages. */
export function TranslationSection({
    form,
    editable,
    providers,
    keySaved,
    problem,
}: Props & { providers: string[]; keySaved: boolean; problem: TranslationProblem | null }) {
    const t = useT();
    const base = useBase();
    const formatDateTime = useFormatDateTime();
    const { busy, run } = useVisitLock();
    // Translation services take no model: they translate text alone.
    const machine = form.data.ai_provider === 'deepl' || form.data.ai_provider === 'tencent';
    return (
        <Panel title={t('Translation')}>
            <SelectField
                id="support_ai_provider"
                label={t('Translation provider')}
                hint={t('Agents can have messages and their replies translated.')}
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
                    { value: 'deepl', label: 'DeepL' },
                    { value: 'tencent', label: t('Tencent Machine Translation') },
                ].filter((o) => providers.includes(o.value))}
                error={form.errors.ai_provider}
            />
            {form.data.ai_provider !== '' ? (
                <>
                    <SwitchField
                        id="support_ai_replies"
                        label={t('Translate agents’ replies automatically')}
                        description={t('Only when the visitor uses another language.')}
                        checked={form.data.ai_replies}
                        disabled={!editable}
                        onCheckedChange={(checked) => form.setData('ai_replies', checked)}
                    />
                    <SwitchField
                        id="support_ai_visitors"
                        label={t('Translate visitors’ messages automatically')}
                        description={t('Each message is charged by the provider, however many a visitor sends.')}
                        checked={form.data.ai_visitors}
                        disabled={!editable}
                        onCheckedChange={(checked) => form.setData('ai_visitors', checked)}
                    />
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
                    {machine ? null : (
                        <TextField
                            id="support_ai_model"
                            label={t('Model')}
                            hint={t('Leave empty for the provider’s default model.')}
                            disabled={!editable}
                            value={form.data.ai_model}
                            onChange={(e) => form.setData('ai_model', e.target.value)}
                            error={form.errors.ai_model}
                        />
                    )}
                    {form.data.ai_provider === 'tencent' ? (
                        <TextField
                            id="support_ai_key_id"
                            label="SecretId"
                            disabled={!editable}
                            value={form.data.ai_key_id}
                            onChange={(e) => form.setData('ai_key_id', e.target.value)}
                            error={form.errors.ai_key_id}
                        />
                    ) : null}
                    <PasswordField
                        id="support_ai_key"
                        label={form.data.ai_provider === 'tencent' ? 'SecretKey' : t('API key')}
                        hint={
                            keySaved
                                ? t('Set. Leave empty to keep it.')
                                : form.data.ai_provider === 'deepl'
                                  ? t('A free API key ends in :fx and uses DeepL’s free API.')
                                  : undefined
                        }
                        autoComplete="new-password"
                        saved={keySaved}
                        disabled={!editable}
                        value={form.data.ai_key}
                        onChange={(e) => form.setData('ai_key', e.target.value)}
                        error={form.errors.ai_key}
                    />
                    {problem ? (
                        <Alert variant="destructive">
                            <AlertTitle>
                                {t('The last translation failed ({time})', { time: formatDateTime(problem.at) })}
                            </AlertTitle>
                            <AlertDescription>{problem.reason}</AlertDescription>
                        </Alert>
                    ) : null}
                    {editable ? (
                        <div className="flex items-center gap-3">
                            <Button
                                type="button"
                                variant="outline"
                                disabled={busy || form.isDirty}
                                onClick={() =>
                                    run((opts) =>
                                        router.post(
                                            `${base}/support/settings/translation-tests`,
                                            {},
                                            { ...opts, preserveScroll: true, preserveState: true },
                                        ),
                                    )
                                }
                            >
                                {busy ? t('Testing…') : t('Test translation')}
                            </Button>
                            {form.isDirty ? (
                                <span className="text-xs text-zinc-500 dark:text-zinc-400">
                                    {t('Save first: the test uses the saved settings.')}
                                </span>
                            ) : null}
                        </div>
                    ) : null}
                </>
            ) : null}
        </Panel>
    );
}

/** The chat button for the console's website, and what chats keep: files, and blocked visitors. */
export function WebsiteSection({ form, editable, widgetUrl, blocks }: Props & { widgetUrl: string; blocks: Block[] }) {
    const t = useT();
    return (
        <>
            <Panel title={t('Chat button for your website')}>
                <p className="text-sm text-zinc-500 dark:text-zinc-400">
                    {t('Paste this before </body> on every page that should show the button.')}
                </p>
                <CopyableSnippet value={`<script src="${widgetUrl}" async></script>`} />
            </Panel>
            {form.data.mode === 'own' ? (
                <>
                    <Panel title={t('Data')}>
                        <ToggleNumber
                            id="support_file_days"
                            label={t('Delete chat files')}
                            description={t('Counted from when the chat ended. The messages stay.')}
                            unit={t('days')}
                            value={form.data.file_days}
                            start={90}
                            max={3650}
                            disabled={!editable}
                            error={form.errors.file_days}
                            onChange={(value) => form.setData('file_days', value)}
                        />
                        <ToggleNumber
                            id="support_chat_days"
                            label={t('Delete chats')}
                            description={t('Counted from when the chat ended. Messages and files go with it.')}
                            unit={t('days')}
                            value={form.data.chat_days}
                            start={365}
                            max={3650}
                            disabled={!editable}
                            error={form.errors.chat_days}
                            onChange={(value) => form.setData('chat_days', value)}
                        />
                    </Panel>
                    <BlockedVisitors blocks={blocks} editable={editable} />
                </>
            ) : null}
        </>
    );
}
