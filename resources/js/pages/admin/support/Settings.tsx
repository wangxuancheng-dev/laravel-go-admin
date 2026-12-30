import { useForm } from '@inertiajs/react';
import { Clock, Globe, Languages, MessageSquareText, Users, type LucideIcon } from 'lucide-react';
import { useEffect, useState, type FormEvent } from 'react';

import { Page } from '@/components/page';
import { Button } from '@/components/ui/button';
import { useUnsavedChanges } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';
import { cn, useBase, useCan } from '@/lib/utils';

import { type Block } from './BlockedVisitors';
import type { TranslationProblem } from './desk';
import { ChatTagsPanel } from './ChatTagsPanel';
import {
    AutomationSection,
    MessagesSection,
    ReceptionSection,
    TranslationSection,
    WebsiteSection,
    type Account,
    type SettingsData,
    type SupportSettings,
} from './SettingsSections';

type Section = 'reception' | 'automation' | 'messages' | 'translation' | 'website';

// The section a field's error shows in.
const fieldSections: [RegExp, Section][] = [
    [/^(mode|strategy|links|agents|capacity)/, 'reception'],
    [/^(idle_minutes|reassign_minutes|hours)/, 'automation'],
    [/^(welcome|greeting|recall_minutes|edit_minutes|tags)/, 'messages'],
    [/^ai_/, 'translation'],
    [/^(file_days|chat_days)/, 'website'],
];

const sectionOf = (field: string) => fieldSections.find(([pattern]) => pattern.test(field))?.[1];

export default function SupportSettingsPage({
    support,
    providers,
    widget_url,
    accounts,
    translation,
    max_agents,
    blocks,
    translation_problem,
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
    /** Why the latest translation failed, until one works. */
    translation_problem: TranslationProblem | null;
}) {
    const t = useT();
    const base = useBase();
    const editable = useCan()('settings.manage');
    const [hasKey, setHasKey] = useState(support.has_ai_key);
    const [section, setSection] = useState<Section>('reception');
    const { has_ai_key: _, ...saved } = support;
    const form = useForm<SettingsData>({
        ...saved,
        ai_key: '',
        hours: { ...support.hours, days: support.hours.days ?? [] },
    });
    useUnsavedChanges(form.isDirty && !form.processing);
    // The server forgets the key when the provider, its base URL or Tencent's SecretId changes.
    const keySaved =
        hasKey &&
        form.data.ai_provider === support.ai_provider &&
        (form.data.ai_provider !== 'openai_compatible' || form.data.ai_base_url === support.ai_base_url) &&
        (form.data.ai_provider !== 'tencent' || form.data.ai_key_id === support.ai_key_id);

    useEffect(() => {
        setHasKey(support.has_ai_key);
    }, [support.has_ai_key]);

    const own = form.data.mode === 'own';
    const sections: [Section, string, LucideIcon, boolean][] = [
        ['reception', t('Reception'), Users, true],
        ['automation', t('Automation'), Clock, own],
        ['messages', t('Messages'), MessageSquareText, own],
        ['translation', t('Translation'), Languages, own && translation],
        ['website', t('Website and data'), Globe, form.data.mode !== 'off'],
    ];
    const shown = sections.filter(([, , , visible]) => visible);
    const current = shown.some(([key]) => key === section) ? section : 'reception';
    const failing = new Set(Object.keys(form.errors).map(sectionOf));

    function submit(event: FormEvent) {
        event.preventDefault();
        if (!editable) return;
        form.put(`${base}/support/settings`, {
            preserveScroll: true,
            onSuccess: () => {
                if (form.data.ai_key.trim() !== '') setHasKey(true);
                form.setData('ai_key', '');
                form.setDefaults();
            },
            onError: (errors) => {
                const first = sectionOf(Object.keys(errors)[0] ?? '');
                if (first) setSection(first);
            },
        });
    }

    return (
        <Page
            title={t('Support settings')}
            breadcrumbs={[{ label: t('Support'), href: `${base}/support/chats` }, { label: t('Settings') }]}
        >
            <form autoComplete="off" onSubmit={submit} className="grid gap-6 lg:grid-cols-[12rem_minmax(0,44rem)]">
                <nav className="flex gap-1 overflow-x-auto lg:sticky lg:top-4 lg:flex-col lg:self-start">
                    {shown.map(([key, label, Icon]) => (
                        <button
                            key={key}
                            type="button"
                            aria-current={current === key ? 'page' : undefined}
                            onClick={() => setSection(key)}
                            className={cn(
                                'flex items-center gap-2 rounded-lg px-3 py-2 text-sm whitespace-nowrap transition-colors',
                                current === key
                                    ? 'bg-zinc-100 font-medium text-zinc-900 dark:bg-zinc-800 dark:text-zinc-50'
                                    : 'text-zinc-600 hover:bg-zinc-50 hover:text-zinc-900 dark:text-zinc-400 dark:hover:bg-zinc-900 dark:hover:text-zinc-50',
                            )}
                        >
                            <Icon className="size-4" />
                            {label}
                            {failing.has(key) ? <span className="ml-auto size-1.5 rounded-full bg-red-500" /> : null}
                        </button>
                    ))}
                </nav>
                <div className="min-w-0 space-y-6">
                    {current === 'reception' ? (
                        <ReceptionSection form={form} editable={editable} accounts={accounts} maxAgents={max_agents} />
                    ) : current === 'automation' ? (
                        <AutomationSection form={form} editable={editable} />
                    ) : current === 'messages' ? (
                        <>
                            <MessagesSection form={form} editable={editable} />
                            <ChatTagsPanel form={form} editable={editable} />
                        </>
                    ) : current === 'translation' ? (
                        <TranslationSection
                            form={form}
                            editable={editable}
                            providers={providers}
                            keySaved={keySaved}
                            problem={translation_problem}
                        />
                    ) : (
                        <WebsiteSection form={form} editable={editable} widgetUrl={widget_url} blocks={blocks} />
                    )}
                    {editable && form.isDirty ? (
                        <div className="sticky bottom-4 z-10 flex items-center justify-between gap-3 rounded-xl border border-zinc-200 bg-white/95 px-4 py-3 shadow-lg backdrop-blur dark:border-zinc-800 dark:bg-zinc-950/95">
                            <span className="text-sm text-zinc-600 dark:text-zinc-300">
                                {t('You have unsaved changes.')}
                            </span>
                            <div className="flex gap-2">
                                <Button
                                    type="button"
                                    variant="ghost"
                                    disabled={form.processing}
                                    onClick={() => form.reset()}
                                >
                                    {t('Discard')}
                                </Button>
                                <Button disabled={form.processing}>
                                    {form.processing ? t('Saving...') : t('Save')}
                                </Button>
                            </div>
                        </div>
                    ) : null}
                </div>
            </form>
        </Page>
    );
}
