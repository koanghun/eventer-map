import { useEffect, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { useTranslation } from 'react-i18next';
import { useAuth } from '../context/AuthContext';
import { toast } from '../store/useToastStore';
import { postUsersMeLinkX, postUsersMeReauthX } from '../api/generated/user/user';
import {
    X_OAUTH_CHANNEL,
    type XOAuthBroadcastMessage,
    consumePendingXOAuth,
    peekPendingXOAuth,
} from '../lib/xOAuth';

// Deduplicate StrictMode double-mounts per callback state+code/error.
const startedCallbacks = new Set<string>();

export function useXOAuthCallback() {
    const { t } = useTranslation();
    const navigate = useNavigate();
    const [searchParams] = useSearchParams();
    const { isAuthenticated, isLoading, xLogin, refreshUser, deleteAccount } = useAuth();
    const [statusMessage, setStatusMessage] = useState<string>(
        t('auth.processingXLogin', 'Processing X authentication...')
    );
    const [showHomeButton, setShowHomeButton] = useState(false);

    const code = searchParams.get('code') || '';
    const state = searchParams.get('state') || '';
    const oauthError = searchParams.get('error') || '';
    const oauthErrorDesc = searchParams.get('error_description') || '';

    useEffect(() => {
        const pendingPeek = peekPendingXOAuth();

        // Wait for AuthContext session restoration only in redirect-fallback link/reauth flows.
        if (pendingPeek && (pendingPeek.mode === 'link' || pendingPeek.mode === 'reauth') && isLoading) {
            return;
        }

        const dedupKey = `${state}:${code || oauthError}`;
        if (startedCallbacks.has(dedupKey)) {
            return;
        }
        startedCallbacks.add(dedupKey);

        const handleRedirectFallback = async () => {
            const pending = consumePendingXOAuth();
            if (!pending) {
                setStatusMessage(t('auth.xCallbackCloseHint', 'Please close this window and return to the app.'));
                setShowHomeButton(true);
                return;
            }

            if (oauthError) {
                if (oauthError !== 'access_denied') {
                    toast.error(oauthErrorDesc || t('auth.xAuthFailed', 'X authentication failed.'));
                }
                navigate('/', { replace: true });
                return;
            }

            if (!code || !state || pending.state !== state) {
                toast.error(t('errors.api.X_OAUTH_STATE_INVALID', 'Your X authentication session is invalid or expired. Please try again.'));
                navigate('/', { replace: true });
                return;
            }

            try {
                if (pending.mode === 'login') {
                    await xLogin(code, state);
                } else if (pending.mode === 'link') {
                    if (!isAuthenticated) {
                        toast.error(t('auth.loginRequired', 'Login is required'));
                        navigate('/', { replace: true });
                        return;
                    }
                    await postUsersMeLinkX({ code, state });
                    await refreshUser();
                    toast.success(t('profile.xLinked', 'X account linked successfully.'));
                } else if (pending.mode === 'reauth') {
                    if (!isAuthenticated) {
                        toast.error(t('auth.loginRequired', 'Login is required'));
                        navigate('/', { replace: true });
                        return;
                    }
                    const { xReauthToken } = await postUsersMeReauthX({ code, state });
                    await deleteAccount(undefined, undefined, xReauthToken);
                }
            } catch (err: any) {
                const fallback =
                    pending.mode === 'link'
                        ? t('profile.xLinkFailed', 'Failed to link X account.')
                        : pending.mode === 'reauth'
                          ? t('profile.deleteAccountFailed', 'Failed to delete your account.')
                          : t('auth.loginFailed', 'Login failed.');
                toast.apiError(err, fallback);
            } finally {
                navigate('/', { replace: true });
            }
        };

        // Case A: Redirect fallback in the same tab (sessionStorage carries pending state).
        if (pendingPeek) {
            void handleRedirectFallback();
            return;
        }

        // Case B: Popup mode -> send result via BroadcastChannel and wait briefly for parent ACK.
        if (typeof BroadcastChannel !== 'undefined' && state) {
            const channel = new BroadcastChannel(X_OAUTH_CHANNEL);
            let acked = false;

            const ackTimer = setTimeout(() => {
                channel.close();
                if (!acked) {
                    setStatusMessage(t('auth.xCallbackCloseHint', 'Please close this window and return to the app.'));
                    setShowHomeButton(true);
                }
            }, 600);

            channel.onmessage = (event: MessageEvent<XOAuthBroadcastMessage>) => {
                if (event.data?.type === 'x-oauth-ack' && event.data.state === state) {
                    acked = true;
                    clearTimeout(ackTimer);
                    channel.close();
                    setStatusMessage(t('auth.xCallbackComplete', 'Authentication complete. You can close this window if it does not close automatically.'));
                    setShowHomeButton(true);
                    window.close();
                }
            };

            channel.postMessage({
                type: 'x-oauth-callback',
                state,
                ...(code ? { code } : {}),
                ...(oauthError ? { error: oauthError } : {}),
                ...(oauthErrorDesc ? { errorDescription: oauthErrorDesc } : {}),
            } satisfies XOAuthBroadcastMessage);
            return;
        }

        setStatusMessage(t('auth.xCallbackCloseHint', 'Please close this window and return to the app.'));
        setShowHomeButton(true);
    }, [code, deleteAccount, isAuthenticated, isLoading, navigate, oauthError, oauthErrorDesc, refreshUser, state, t, xLogin]);

    return {
        statusMessage,
        showHomeButton,
        goHome: () => navigate('/', { replace: true }),
    };
}
