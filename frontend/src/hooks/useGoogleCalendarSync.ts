import { useRef, useSyncExternalStore } from 'react';
import { useGoogleLogin } from '@react-oauth/google';
import { useTranslation } from 'react-i18next';
import { useAuth } from '../context/AuthContext';
import { toast } from '../store/useToastStore';
import {
    GOOGLE_CALENDAR_SCOPES,
    GoogleCalendarAuthError,
    buildCalendarEventBody,
    cacheGoogleCalendarToken,
    clearGoogleCalendarSession,
    deleteCalendarEvent,
    getCachedGoogleCalendarToken,
    getGoogleCalendarSessionEpoch,
    upsertCalendarEvent,
    type CalendarEventSource,
} from '../lib/googleCalendar';

const listeners = new Set<() => void>();

function subscribe(listener: () => void): () => void {
    listeners.add(listener);
    window.addEventListener('storage', listener);
    return () => {
        listeners.delete(listener);
        window.removeEventListener('storage', listener);
    };
}

function preferenceKey(userId: string): string {
    return `googleCalendarSync:${userId}`;
}

function readPreference(userId: string | undefined): boolean {
    if (!userId) return false;
    try {
        return window.localStorage.getItem(preferenceKey(userId)) === 'true';
    } catch {
        return false;
    }
}

function writePreference(userId: string, enabled: boolean): void {
    try {
        if (enabled) window.localStorage.setItem(preferenceKey(userId), 'true');
        else window.localStorage.removeItem(preferenceKey(userId));
    } catch {
        // Ignore storage errors (e.g. private browsing / quota exceeded)
    }
    listeners.forEach((listener) => listener());
}

type TokenAction = (token: string) => Promise<void>;

/**
 * Syncs attended events to an 'Eventer Map' calendar the app creates in the user's Google account.
 * Every entry point must run inside a click handler: the consent popup needs a user gesture.
 */
export function useGoogleCalendarSync() {
    const { t } = useTranslation();
    const { user } = useAuth();
    const userId = user?.id;
    const isAvailable = Boolean(user?.isGoogleLinked);
    const preference = useSyncExternalStore(subscribe, () => readPreference(userId));
    const pendingAction = useRef<{ run: TokenAction; epoch: number } | null>(null);

    const failed = (error: unknown) => {
        if (error instanceof GoogleCalendarAuthError) clearGoogleCalendarSession();
        toast.error(t('googleCalendar.syncFailed', 'Failed to sync with Google Calendar.'));
    };

    const requestToken = useGoogleLogin({
        scope: GOOGLE_CALENDAR_SCOPES.join(' '),
        overrideScope: true,
        prompt: '',
        onSuccess: (response) => {
            const pending = pendingAction.current;
            pendingAction.current = null;
            if (!pending || pending.epoch !== getGoogleCalendarSessionEpoch()) return;
            const granted = response.scope.split(' ');
            if (!GOOGLE_CALENDAR_SCOPES.every((scope) => granted.includes(scope))) {
                toast.error(t('googleCalendar.permissionDenied', 'Google Calendar access was not granted.'));
                return;
            }
            cacheGoogleCalendarToken(response.access_token, response.expires_in);
            pending.run(response.access_token).catch(failed);
        },
        onError: () => {
            pendingAction.current = null;
            toast.error(t('googleCalendar.permissionDenied', 'Google Calendar access was not granted.'));
        },
        onNonOAuthError: () => {
            pendingAction.current = null;
        },
    });

    const withToken = (action: TokenAction) => {
        const token = getCachedGoogleCalendarToken();
        if (token) {
            action(token).catch(failed);
            return;
        }
        pendingAction.current = { run: action, epoch: getGoogleCalendarSessionEpoch() };
        requestToken();
    };

    /** `saved` resolves to whether the attendance change was saved; the calendar follows only on success. */
    const addEvent = (
        event: CalendarEventSource,
        details: { venueName?: string; address?: string; url: string },
        saved: Promise<boolean> = Promise.resolve(true)
    ) => {
        const body = buildCalendarEventBody(event, details);
        if (!body) return;
        withToken(async (token) => {
            if (!(await saved)) return;
            await upsertCalendarEvent(token, body);
            toast.success(t('googleCalendar.added', 'Added to Google Calendar.'));
        });
    };

    const removeEvent = (eventId: string, saved: Promise<boolean> = Promise.resolve(true)) => {
        withToken(async (token) => {
            if (!(await saved)) return;
            if (!(await deleteCalendarEvent(token, eventId))) return;
            toast.success(t('googleCalendar.removed', 'Removed from Google Calendar.'));
        });
    };

    const enableAutoSync = () => {
        if (!userId) return;
        withToken(async () => {
            writePreference(userId, true);
            toast.success(t('googleCalendar.autoSyncEnabled', 'Attended events will be added to Google Calendar.'));
        });
    };

    const disableAutoSync = () => {
        if (userId) writePreference(userId, false);
    };

    return {
        isAvailable,
        isAutoSyncEnabled: isAvailable && preference,
        addEvent,
        removeEvent,
        enableAutoSync,
        disableAutoSync,
    };
}
