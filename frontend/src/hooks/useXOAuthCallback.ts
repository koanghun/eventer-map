import { useEffect } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { useTranslation } from 'react-i18next';
import { useAuth } from '../context/AuthContext';
import { toast } from '../store/useToastStore';
import { postUsersMeLinkX, postUsersMeReauthX } from '../api/generated/user/user';
import { consumePendingXOAuth, peekPendingXOAuth } from '../lib/xOAuth';

// Deduplicate StrictMode double-mounts per callback state+code/error.
const startedCallbacks = new Set<string>();

export function useXOAuthCallback() {
    const { t } = useTranslation();
    const navigate = useNavigate();
    const [searchParams] = useSearchParams();
    const { isAuthenticated, isLoading, xLogin, refreshUser, deleteAccount } = useAuth();

    const code = searchParams.get('code') || '';
    const state = searchParams.get('state') || '';
    const oauthError = searchParams.get('error') || '';
    const oauthErrorDesc = searchParams.get('error_description') || '';

    useEffect(() => {
        const pendingPeek = peekPendingXOAuth();

        // Link/reauth need the restored session before calling the API.
        if (pendingPeek && (pendingPeek.mode === 'link' || pendingPeek.mode === 'reauth') && isLoading) {
            return;
        }

        const dedupKey = `${state}:${code || oauthError}`;
        if (startedCallbacks.has(dedupKey)) {
            return;
        }
        startedCallbacks.add(dedupKey);

        const handleCallback = async () => {
            const pending = consumePendingXOAuth();
            const returnTo = pending && pending.mode !== 'reauth' ? pending.returnTo : '/';

            if (oauthError) {
                if (oauthError !== 'access_denied') {
                    toast.error(oauthErrorDesc || t('auth.xAuthFailed', 'X authentication failed.'));
                }
                navigate(returnTo, { replace: true });
                return;
            }

            if (!pending || !code || !state || pending.state !== state) {
                toast.error(t('errors.api.X_OAUTH_STATE_INVALID', 'Your X authentication session is invalid or expired. Please try again.'));
                navigate(returnTo, { replace: true });
                return;
            }

            try {
                if (pending.mode === 'login') {
                    await xLogin(code, state);
                } else if (!isAuthenticated) {
                    toast.error(t('auth.loginRequired', 'Login is required'));
                } else if (pending.mode === 'link') {
                    await postUsersMeLinkX({ code, state });
                    await refreshUser();
                    toast.success(t('profile.xLinked', 'X account linked successfully.'));
                } else {
                    const { xReauthToken } = await postUsersMeReauthX({ code, state });
                    await deleteAccount(undefined, undefined, xReauthToken);
                }
            } catch (err: any) {
                const fallback =
                    pending.mode === 'link'
                        ? t('profile.xLinkFailed', 'Failed to link X account.')
                        : pending.mode === 'reauth'
                          ? t('profile.deleteXReauthFailed', 'X re-authentication failed.')
                          : t('auth.loginFailed', 'Login failed.');
                toast.apiError(err, fallback);
            } finally {
                navigate(returnTo, { replace: true });
            }
        };

        void handleCallback();
    }, [code, deleteAccount, isAuthenticated, isLoading, navigate, oauthError, oauthErrorDesc, refreshUser, state, t, xLogin]);
}
