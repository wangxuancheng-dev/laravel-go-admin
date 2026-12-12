export type Locale = 'en' | 'zh';

type LocaleDef = {
    /** English UI label key shown in the switcher (translated via t()). */
    label: string;
    /** <html lang> */
    htmlLang: string;
    /** Intl / toLocaleString tag */
    intl: string;
    /** Browser language prefixes that map here (e.g. zh → zh-CN). */
    match: string[];
};

/**
 * Single place to register UI languages. Add `locales/<code>.json` (English
 * source strings as keys) and one entry here; i18n, the switcher, and
 * date/number formatting all read from this table. English needs no file.
 */
export const catalog: Record<Locale, LocaleDef> = {
    en: {
        label: 'English',
        htmlLang: 'en',
        intl: 'en-US',
        match: ['en'],
    },
    zh: {
        label: 'Chinese',
        htmlLang: 'zh-CN',
        intl: 'zh-CN',
        match: ['zh'],
    },
};

export const defaultLocale: Locale = 'zh';

export const localeOptions: { id: Locale; label: string }[] = (Object.entries(catalog) as [Locale, LocaleDef][]).map(
    ([id, def]) => ({ id, label: def.label }),
);

export function isLocale(value: string | null | undefined): value is Locale {
    return !!value && value in catalog;
}

export function localeFromTag(tag: string): Locale {
    const lower = tag.trim().toLowerCase();
    for (const [id, def] of Object.entries(catalog) as [Locale, LocaleDef][]) {
        if (def.match.some((prefix) => lower === prefix || lower.startsWith(prefix + '-'))) {
            return id;
        }
    }
    return defaultLocale;
}

export function intlOf(locale: Locale): string {
    return catalog[locale].intl;
}

export function htmlLangOf(locale: Locale): string {
    return catalog[locale].htmlLang;
}
