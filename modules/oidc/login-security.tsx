import { useForm } from '@inertiajs/react';
import { useEffect, useState, type FormEvent } from 'react';

import { PasswordField, TextField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { RequestError, requestJSON } from '@/lib/http';
import { useUnsavedChanges } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';
import { useBase } from '@/lib/utils';

type OIDCLogin = {
    display_name: string;
    issuer: string;
    authorize_url: string;
    token_url: string;
    userinfo_url: string;
    client_id: string;
    has_secret: boolean;
    scopes: string;
};

type DiscoveryResult = {
    issuer?: string;
    authorization_endpoint?: string;
    token_endpoint?: string;
    userinfo_endpoint?: string;
    errors?: { issuer?: string[] };
    message?: string;
};

export default function OIDCLoginForm({ login, callback }: { login: OIDCLogin; callback: string }) {
    const base = useBase();
    const t = useT();
    const [hasSecret, setHasSecret] = useState(login.has_secret);
    const [discovering, setDiscovering] = useState(false);
    const [discoverError, setDiscoverError] = useState<string | undefined>();
    const form = useForm({
        display_name: login.display_name,
        issuer: login.issuer,
        authorize_url: login.authorize_url,
        token_url: login.token_url,
        userinfo_url: login.userinfo_url,
        client_id: login.client_id,
        client_secret: '',
        scopes: login.scopes,
    });
    useUnsavedChanges(form.isDirty && !form.processing);

    useEffect(() => {
        setHasSecret(login.has_secret);
        // The server may fill these in on save, which is not an edit.
        const urls = {
            authorize_url: login.authorize_url,
            token_url: login.token_url,
            userinfo_url: login.userinfo_url,
        };
        form.setData((prev) => ({ ...prev, ...urls }));
        form.setDefaults(urls);
    }, [login.has_secret, login.authorize_url, login.token_url, login.userinfo_url]);

    async function discover() {
        const issuer = form.data.issuer.trim();
        if (!issuer || discovering) return;
        setDiscovering(true);
        setDiscoverError(undefined);
        try {
            const data = await requestJSON<DiscoveryResult>(`${base}/login-security/oidc/discover`, {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ issuer }),
            });
            if (data?.authorization_endpoint) form.setData('authorize_url', data.authorization_endpoint);
            if (data?.token_endpoint) form.setData('token_url', data.token_endpoint);
            if (data?.userinfo_endpoint) form.setData('userinfo_url', data.userinfo_endpoint);
        } catch (error) {
            setDiscoverError(error instanceof RequestError ? error.message : 'Discovery failed.');
        } finally {
            setDiscovering(false);
        }
    }

    function submit(event: FormEvent) {
        event.preventDefault();
        form.put(`${base}/login-security/oidc`, {
            preserveScroll: true,
            onSuccess: () => {
                if (form.data.client_secret.trim() !== '') setHasSecret(true);
                else if (form.data.client_id.trim() === '') setHasSecret(false);
                form.setData('client_secret', '');
                form.setDefaults();
            },
        });
    }

    return (
        <form className="mt-6 space-y-6" autoComplete="off" onSubmit={submit}>
            <Card>
                <CardHeader>
                    <CardTitle>{t('OIDC login')}</CardTitle>
                </CardHeader>
                <CardContent className="max-w-xl space-y-4">
                    <TextField
                        id="oidc_login_display_name"
                        label={t('Display name')}
                        placeholder="Okta"
                        autoComplete="off"
                        value={form.data.display_name}
                        onChange={(e) => form.setData('display_name', e.target.value)}
                        error={form.errors.display_name}
                    />
                    <div className="flex items-end gap-2">
                        <div className="min-w-0 flex-1">
                            <TextField
                                id="oidc_login_issuer"
                                label={t('Issuer / Discovery URL')}
                                placeholder="https://example.okta.com"
                                autoComplete="off"
                                value={form.data.issuer}
                                onChange={(e) => {
                                    setDiscoverError(undefined);
                                    form.setData('issuer', e.target.value);
                                }}
                                error={discoverError ? t(discoverError) : form.errors.issuer}
                            />
                        </div>
                        <Button
                            type="button"
                            variant="outline"
                            disabled={discovering || form.data.issuer.trim() === ''}
                            onClick={discover}
                        >
                            {discovering ? t('Discovering...') : t('Discover')}
                        </Button>
                    </div>
                    <TextField
                        id="oidc_login_authorize_url"
                        label={t('Authorization URL')}
                        placeholder="https://example.okta.com/oauth2/v1/authorize"
                        autoComplete="off"
                        value={form.data.authorize_url}
                        onChange={(e) => form.setData('authorize_url', e.target.value)}
                        error={form.errors.authorize_url}
                    />
                    <TextField
                        id="oidc_login_token_url"
                        label={t('Token URL')}
                        placeholder="https://example.okta.com/oauth2/v1/token"
                        autoComplete="off"
                        value={form.data.token_url}
                        onChange={(e) => form.setData('token_url', e.target.value)}
                        error={form.errors.token_url}
                    />
                    <TextField
                        id="oidc_login_userinfo_url"
                        label={t('UserInfo URL')}
                        placeholder="https://example.okta.com/oauth2/v1/userinfo"
                        autoComplete="off"
                        value={form.data.userinfo_url}
                        onChange={(e) => form.setData('userinfo_url', e.target.value)}
                        error={form.errors.userinfo_url}
                    />
                    <TextField
                        id="oidc_login_client_id"
                        label={t('Client ID')}
                        autoComplete="off"
                        hint={t('Leave empty to turn OIDC login off.')}
                        value={form.data.client_id}
                        onChange={(e) => form.setData('client_id', e.target.value)}
                        error={form.errors.client_id}
                    />
                    <PasswordField
                        id="oidc_login_client_secret"
                        label={t('Client secret')}
                        autoComplete="new-password"
                        saved={hasSecret}
                        hint={hasSecret ? t('Set. Leave empty to keep it.') : undefined}
                        value={form.data.client_secret}
                        onChange={(e) => form.setData('client_secret', e.target.value)}
                        error={form.errors.client_secret}
                    />
                    <TextField
                        id="oidc_login_scopes"
                        label={t('Scopes')}
                        placeholder="openid profile email"
                        autoComplete="off"
                        value={form.data.scopes}
                        onChange={(e) => form.setData('scopes', e.target.value)}
                        error={form.errors.scopes}
                    />
                    <TextField
                        id="oidc_login_callback"
                        label={t('Redirect URL')}
                        autoComplete="off"
                        readOnly
                        value={callback}
                    />
                </CardContent>
            </Card>
            <Button disabled={form.processing}>{form.processing ? t('Saving...') : t('Save')}</Button>
        </form>
    );
}
