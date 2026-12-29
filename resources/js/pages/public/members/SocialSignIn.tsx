import { Button } from '@/components/ui/button';
import { useT } from '@/lib/i18n';
import { useMemberApp } from '@/lib/member-app';

const names: Record<string, string> = { google: 'Google', github: 'GitHub', microsoft: 'Microsoft' };

/**
 * Buttons for the outside accounts members may sign in with; nothing when there are none, or in a
 * workspace's own app: Google refuses to sign anyone in inside one.
 */
export function SocialSignIn({ providers = [] }: { providers?: string[] }) {
    const t = useT();
    const inApp = useMemberApp();
    if (providers.length === 0 || inApp) return null;
    return (
        <div className="mt-6 grid gap-3">
            <div className="flex items-center gap-3 text-xs text-muted-foreground">
                <span className="h-px flex-1 bg-border" />
                {t('or')}
                <span className="h-px flex-1 bg-border" />
            </div>
            {providers.map((provider) => (
                <Button key={provider} asChild variant="outline" className="w-full">
                    <a href={`/members/auth/${provider}/redirect`}>
                        {t('Sign in with {provider}', { provider: names[provider] ?? provider })}
                    </a>
                </Button>
            ))}
        </div>
    );
}
