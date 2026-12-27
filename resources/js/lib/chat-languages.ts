/** The languages chats offer, each in its own words, so a visitor finds theirs whatever the page is shown in. */
export const chatLanguages = [
    { value: 'en', label: 'English' },
    { value: 'zh-CN', label: '简体中文' },
    { value: 'zh-TW', label: '繁體中文' },
    { value: 'ja', label: '日本語' },
    { value: 'ko', label: '한국어' },
    { value: 'es', label: 'Español' },
    { value: 'fr', label: 'Français' },
    { value: 'de', label: 'Deutsch' },
    { value: 'pt', label: 'Português' },
    { value: 'ru', label: 'Русский' },
    { value: 'ar', label: 'العربية' },
    { value: 'vi', label: 'Tiếng Việt' },
    { value: 'th', label: 'ไทย' },
    { value: 'id', label: 'Bahasa Indonesia' },
];

type Option = { value: string; label: string };

/** The option for a language tag: the same tag, else the same language, so en-US finds en. */
export function findLanguage(options: Option[], tag: string): Option | undefined {
    const wanted = tag.toLowerCase();
    return (
        options.find((l) => l.value.toLowerCase() === wanted) ??
        options.find((l) => l.value.split('-')[0] === wanted.split('-')[0])
    );
}

/**
 * The languages to pick from with `tag` among them as written: translations are stored under the reader's own tag,
 * such as zh, and one stored as zh-CN would not be found again.
 */
export function languageOptions(tag: string): Option[] {
    const known = findLanguage(chatLanguages, tag);
    if (!known) return [{ value: tag, label: tag }, ...chatLanguages];
    return chatLanguages.map((l) => (l === known ? { ...l, value: tag } : l));
}
