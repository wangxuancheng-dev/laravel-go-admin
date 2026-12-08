import {
    startAuthentication,
    startRegistration,
    type PublicKeyCredentialCreationOptionsJSON,
    type PublicKeyCredentialRequestOptionsJSON,
} from '@simplewebauthn/browser';

function xsrfToken() {
    const match = document.cookie.match(/(?:^|; )XSRF-TOKEN=([^;]*)/);
    return match ? decodeURIComponent(match[1]) : '';
}

async function postJSON(url: string, body?: unknown) {
    const res = await fetch(url, {
        method: 'POST',
        credentials: 'same-origin',
        headers: {
            Accept: 'application/json',
            'Content-Type': 'application/json',
            'X-Requested-With': 'XMLHttpRequest',
            'X-XSRF-TOKEN': xsrfToken(),
        },
        body: body === undefined ? undefined : JSON.stringify(body),
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
        throw new Error((data as { message?: string }).message || res.statusText);
    }
    return data;
}

function creationOptions(payload: unknown): PublicKeyCredentialCreationOptionsJSON {
    const data = payload as { publicKey?: PublicKeyCredentialCreationOptionsJSON };
    return (data.publicKey ?? payload) as PublicKeyCredentialCreationOptionsJSON;
}

function requestOptions(payload: unknown): PublicKeyCredentialRequestOptionsJSON {
    const data = payload as { publicKey?: PublicKeyCredentialRequestOptionsJSON };
    return (data.publicKey ?? payload) as PublicKeyCredentialRequestOptionsJSON;
}

/** Register a new passkey for the signed-in user. */
export async function registerPasskey(base: string, currentPassword: string, code = '', name = 'Passkey') {
    const options = await postJSON(`${base}/profile/passkeys/options`, {
        current_password: currentPassword,
        code,
    });
    const attestation = await startRegistration({ optionsJSON: creationOptions(options) });
    await postJSON(`${base}/profile/passkeys?name=${encodeURIComponent(name)}`, attestation);
}

/** Offer discoverable passkeys in the browser's autofill prompt; resolves once one is chosen. */
export async function loginWithPasskeyConditional() {
    const options = await postJSON('/passkeys/login/conditional-options');
    const assertion = await startAuthentication({
        optionsJSON: requestOptions(options),
        useBrowserAutofill: true,
    });
    const result = (await postJSON('/passkeys/login', assertion)) as { redirect?: string };
    return result.redirect || '/dashboard';
}

/** Sign in with a passkey for the given email. Returns redirect path when successful. */
export async function loginWithPasskey(email: string) {
    const options = await postJSON('/passkeys/login/options', { email });
    const assertion = await startAuthentication({ optionsJSON: requestOptions(options) });
    const result = (await postJSON('/passkeys/login', assertion)) as { redirect?: string };
    return result.redirect || '/dashboard';
}
