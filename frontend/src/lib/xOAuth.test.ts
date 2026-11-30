import { consumePendingXOAuth, startXOAuthRedirect } from './xOAuth';

const AUTHORIZE_URL = 'https://x.com/i/oauth2/authorize?state=abc123&code_challenge=c';

describe('startXOAuthRedirect', () => {
    const originalLocation = window.location;
    let assign: jest.Mock;

    beforeEach(() => {
        sessionStorage.clear();
        assign = jest.fn();
        delete (window as any).location;
        (window as any).location = { pathname: '/events', search: '?venueId=7', hash: '', assign };
    });

    afterEach(() => {
        (window as any).location = originalLocation;
    });

    it('navigates this tab to X and remembers mode, state and the current page', async () => {
        await startXOAuthRedirect('login', async () => AUTHORIZE_URL);

        expect(assign).toHaveBeenCalledWith(AUTHORIZE_URL);
        expect(consumePendingXOAuth()).toMatchObject({ mode: 'login', state: 'abc123', returnTo: '/events?venueId=7' });
        expect(consumePendingXOAuth()).toBeNull();
    });

    it('refuses authorize URLs that are not X', async () => {
        await expect(
            startXOAuthRedirect('login', async () => 'https://evil.example/i/oauth2/authorize?state=abc123')
        ).rejects.toThrow('Invalid X authorization URL');

        expect(assign).not.toHaveBeenCalled();
        expect(consumePendingXOAuth()).toBeNull();
    });

    it('never returns to an off-site or callback path', async () => {
        (window as any).location.pathname = '//evil.example';
        (window as any).location.search = '';
        await startXOAuthRedirect('link', async () => AUTHORIZE_URL);
        expect(consumePendingXOAuth()?.returnTo).toBe('/');

        (window as any).location.pathname = '/auth/x/callback';
        await startXOAuthRedirect('link', async () => AUTHORIZE_URL);
        expect(consumePendingXOAuth()?.returnTo).toBe('/');
    });
});
