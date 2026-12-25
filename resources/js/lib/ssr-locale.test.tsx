import { renderToString } from 'react-dom/server';
import { describe, expect, it } from 'vite-plus/test';

import { setLocale, setRenderedLocale, useFormatDateTime, useT } from '@/lib/i18n';
import { setRenderedTimezone } from '@/lib/timezone';

function Page() {
    const t = useT();
    const format = useFormatDateTime();
    return `${t('Articles')} ${format('2026-12-01T20:00:00Z')}`;
}

describe('server rendering', () => {
    it("uses each page's own language and timezone", async () => {
        await setLocale('zh');

        setRenderedLocale('zh');
        setRenderedTimezone('Asia/Shanghai');
        expect(renderToString(<Page />)).toBe('文章 2026/12/02 04:00:00');

        setRenderedLocale('en');
        setRenderedTimezone(undefined);
        expect(renderToString(<Page />)).toBe('Articles 12/01/2026, 20:00:00');
    });
});
