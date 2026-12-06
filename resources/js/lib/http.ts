/** The CSRF token the server keeps in the XSRF-TOKEN cookie. */
function xsrfToken() {
    const match = document.cookie.match(/(?:^|;\s*)XSRF-TOKEN=([^;]*)/);
    return match ? decodeURIComponent(match[1]) : '';
}

/** A failed request, with the server's message when it sent one. */
export class RequestError extends Error {
    status: number;

    constructor(status: number, message: string) {
        super(message);
        this.status = status;
    }
}

/**
 * A same-origin JSON request for the few calls that bypass Inertia. Plain fetch
 * doesn't send the CSRF token, and plain HTTP gets no Sec-Fetch-Site header.
 */
export async function requestJSON<T = unknown>(url: string, init: RequestInit = {}): Promise<T | null> {
    const headers = new Headers(init.headers);
    headers.set('Accept', 'application/json');
    headers.set('X-Requested-With', 'XMLHttpRequest');
    headers.set('X-XSRF-TOKEN', xsrfToken());
    const res = await fetch(url, { credentials: 'same-origin', ...init, headers });
    if (!res.ok) {
        const body = (await res.json().catch(() => null)) as { message?: string } | null;
        throw new RequestError(res.status, body?.message ?? `${init.method ?? 'GET'} ${url} failed with ${res.status}`);
    }
    return res.status === 204 ? null : ((await res.json()) as T);
}
