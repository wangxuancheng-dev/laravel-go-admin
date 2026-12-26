import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { PageTitle } from '@/components/page-title';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { useT } from '@/lib/i18n';

type Props = {
    code: string;
};

export default function Impersonate({ code }: Props) {
    const t = useT();
    const form = useForm({});

    function submit(event: FormEvent) {
        event.preventDefault();
        form.post(`/impersonate/${code}`);
    }

    return (
        <div className="flex min-h-svh items-center justify-center bg-muted/40 p-4">
            <PageTitle title={t('Confirm impersonation')} />
            <Card className="w-full max-w-md">
                <CardHeader>
                    <CardTitle>{t('Confirm impersonation')}</CardTitle>
                    <CardDescription>
                        {t(
                            'Continue only if you started this from the platform console. This signs you in as the tenant user.',
                        )}
                    </CardDescription>
                </CardHeader>
                <CardContent>
                    <form onSubmit={submit} className="space-y-4">
                        <Button type="submit" className="w-full" disabled={form.processing}>
                            {t('Sign in')}
                        </Button>
                    </form>
                </CardContent>
            </Card>
        </div>
    );
}
