import { Head, Link, usePage } from '@inertiajs/react';

import { SiteShell } from '@/components/site-shell';
import { Button } from '@/components/ui/button';
import { useT } from '@/lib/i18n';
import type { SharedProps } from '@/types';

export default function Home() {
    const { name, member_auth, support_page } = usePage<SharedProps>().props;
    const t = useT();
    const links: { href: string; label: string }[] = [];
    if (member_auth?.member) {
        links.push({ href: '/members/orders', label: t('My orders') });
        links.push({ href: '/members/account', label: t('My account') });
    } else if (member_auth?.enabled) {
        links.push({ href: '/members/login', label: t('Sign in') });
        links.push({ href: '/members/register', label: t('Create account') });
    }
    if (support_page) links.push({ href: '/support', label: t('Contact support') });

    return (
        <SiteShell className="flex flex-col items-center justify-center text-center">
            <Head title={t('Home')} />
            <h1 className="text-4xl font-semibold tracking-tight text-balance sm:text-5xl">
                {t('Welcome to {name}', { name })}
            </h1>
            <div className="mt-8 flex flex-wrap justify-center gap-3">
                {links.map(({ href, label }, i) => (
                    <Button key={href} asChild size="lg" variant={i === 0 ? 'default' : 'outline'}>
                        <Link href={href}>{label}</Link>
                    </Button>
                ))}
            </div>
        </SiteShell>
    );
}
