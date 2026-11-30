type XOAuthMode = 'login' | 'link' | 'reauth';

interface PendingXOAuth {
    mode: XOAuthMode;
    state: string;
    startedAt: number;
    returnTo: string;
}

const X_OAUTH_PENDING_KEY = 'eventer_x_oauth_pending';
const X_OAUTH_CALLBACK_PATH = '/auth/x/callback';
const PENDING_TTL_MS = 10 * 60 * 1000;
const ALLOWED_X_AUTHORIZE_HOSTS = new Set(['x.com', 'twitter.com']);

function validateAndExtractState(authorizeUrl: string): string {
    let parsed: URL;
    try {
        parsed = new URL(authorizeUrl);
    } catch {
        throw new Error('Invalid X authorization URL');
    }
    if (parsed.protocol !== 'https:' || !ALLOWED_X_AUTHORIZE_HOSTS.has(parsed.hostname)) {
        throw new Error('Invalid X authorization URL');
    }
    const state = parsed.searchParams.get('state');
    if (!state) {
        throw new Error('Missing state parameter in X authorization URL');
    }
    return state;
}

function safeReturnTo(path: unknown): string {
    if (typeof path !== 'string' || !path.startsWith('/') || path.startsWith('//') || path.startsWith(X_OAUTH_CALLBACK_PATH)) {
        return '/';
    }
    return path;
}

export function peekPendingXOAuth(): PendingXOAuth | null {
    try {
        const raw = sessionStorage.getItem(X_OAUTH_PENDING_KEY);
        if (!raw) return null;
        const parsed = JSON.parse(raw) as PendingXOAuth;
        if (
            !parsed ||
            !parsed.state ||
            !parsed.mode ||
            typeof parsed.startedAt !== 'number' ||
            Date.now() - parsed.startedAt > PENDING_TTL_MS
        ) {
            sessionStorage.removeItem(X_OAUTH_PENDING_KEY);
            return null;
        }
        return { ...parsed, returnTo: safeReturnTo(parsed.returnTo) };
    } catch {
        return null;
    }
}

export function consumePendingXOAuth(): PendingXOAuth | null {
    const pending = peekPendingXOAuth();
    try {
        sessionStorage.removeItem(X_OAUTH_PENDING_KEY);
    } catch {
        // Ignore
    }
    return pending;
}

/**
 * Starts X OAuth 2.0 by navigating this tab to X; `useXOAuthCallback` finishes the flow on return.
 * A popup is not used: X pages send Cross-Origin-Opener-Policy, which severs the opener so it can
 * no longer tell a finished popup from a closed one.
 */
export async function startXOAuthRedirect(mode: XOAuthMode, fetchAuthorizeUrl: () => Promise<string>): Promise<void> {
    const authorizeUrl = await fetchAuthorizeUrl();
    const state = validateAndExtractState(authorizeUrl);
    const { pathname, search, hash } = window.location;
    sessionStorage.setItem(
        X_OAUTH_PENDING_KEY,
        JSON.stringify({ mode, state, startedAt: Date.now(), returnTo: safeReturnTo(pathname + search + hash) } satisfies PendingXOAuth)
    );
    window.location.assign(authorizeUrl);
}
