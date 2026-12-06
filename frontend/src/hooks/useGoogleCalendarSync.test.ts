import { act, renderHook } from '@testing-library/react';
import { useGoogleLogin } from '@react-oauth/google';
import { toast } from '../store/useToastStore';
import {
    GOOGLE_CALENDAR_SCOPES,
    GoogleCalendarAuthError,
    cacheGoogleCalendarToken,
    clearGoogleCalendarSession,
    deleteCalendarEvent,
    getCachedGoogleCalendarToken,
    upsertCalendarEvent,
} from '../lib/googleCalendar';
import { useGoogleCalendarSync } from './useGoogleCalendarSync';

jest.mock('@react-oauth/google', () => ({ useGoogleLogin: jest.fn() }));
jest.mock('react-i18next', () => ({
    useTranslation: () => ({ t: (_key: string, fallback: string) => fallback }),
}));
jest.mock('../store/useToastStore', () => ({
    toast: { success: jest.fn(), error: jest.fn() },
}));
const mockUser = { id: 'user-1', isGoogleLinked: true };
jest.mock('../context/AuthContext', () => ({ useAuth: () => ({ user: mockUser }) }));
jest.mock('../lib/googleCalendar', () => ({
    ...jest.requireActual('../lib/googleCalendar'),
    upsertCalendarEvent: jest.fn(),
    deleteCalendarEvent: jest.fn(),
}));

type LoginOptions = {
    onSuccess: (response: { access_token: string; expires_in: number; scope: string }) => void;
};

const mockedUseGoogleLogin = useGoogleLogin as jest.Mock;
const mockedUpsert = upsertCalendarEvent as jest.MockedFunction<typeof upsertCalendarEvent>;
const mockedDelete = deleteCalendarEvent as jest.MockedFunction<typeof deleteCalendarEvent>;
const requestToken = jest.fn();
let loginOptions: LoginOptions;

const EVENT = { id: '3f2504e0-4f89-11d3-9a0c-0305e82c3301', title: 'Live', date: '2026-12-24' };
const DETAILS = { url: 'https://example.com/e/1' };

function grant(scope = ['openid', ...GOOGLE_CALENDAR_SCOPES].join(' ')) {
    return act(async () => {
        loginOptions.onSuccess({ access_token: 'google-token', expires_in: 3600, scope });
    });
}

const flush = () => act(() => new Promise<void>((resolve) => setTimeout(resolve, 0)));

beforeEach(() => {
    jest.clearAllMocks();
    clearGoogleCalendarSession();
    window.localStorage.clear();
    mockedUseGoogleLogin.mockImplementation((options: LoginOptions) => {
        loginOptions = options;
        return requestToken;
    });
    mockedUpsert.mockResolvedValue();
    mockedDelete.mockResolvedValue(true);
});

describe('useGoogleCalendarSync', () => {
    it('asks for consent once, then reuses the token', async () => {
        const { result } = renderHook(() => useGoogleCalendarSync());

        act(() => result.current.addEvent(EVENT, DETAILS));
        expect(requestToken).toHaveBeenCalledTimes(1);
        expect(mockedUpsert).not.toHaveBeenCalled();

        await grant();
        expect(mockedUpsert).toHaveBeenCalledWith('google-token', expect.objectContaining({ summary: 'Live' }));
        expect(toast.success).toHaveBeenCalledWith('Added to Google Calendar.');

        act(() => result.current.addEvent(EVENT, DETAILS));
        await flush();
        expect(requestToken).toHaveBeenCalledTimes(1);
        expect(mockedUpsert).toHaveBeenCalledTimes(2);
    });

    it('does nothing when calendar scopes are not all granted', async () => {
        const { result } = renderHook(() => useGoogleCalendarSync());

        act(() => result.current.addEvent(EVENT, DETAILS));
        await grant(`openid ${GOOGLE_CALENDAR_SCOPES[0]}`);

        expect(mockedUpsert).not.toHaveBeenCalled();
        expect(getCachedGoogleCalendarToken()).toBeNull();
        expect(toast.error).toHaveBeenCalledWith('Google Calendar access was not granted.');
    });

    it('leaves the calendar alone when the attendance change was not saved', async () => {
        cacheGoogleCalendarToken('google-token', 3600);
        const { result } = renderHook(() => useGoogleCalendarSync());

        act(() => result.current.addEvent(EVENT, DETAILS, Promise.resolve(false)));
        act(() => result.current.removeEvent(EVENT.id, Promise.resolve(false)));
        await flush();

        expect(mockedUpsert).not.toHaveBeenCalled();
        expect(mockedDelete).not.toHaveBeenCalled();
    });

    it('drops the token when Google rejects it', async () => {
        cacheGoogleCalendarToken('google-token', 3600);
        mockedUpsert.mockRejectedValue(new GoogleCalendarAuthError('401'));
        const { result } = renderHook(() => useGoogleCalendarSync());

        act(() => result.current.addEvent(EVENT, DETAILS));
        await flush();

        expect(getCachedGoogleCalendarToken()).toBeNull();
        expect(toast.error).toHaveBeenCalledWith('Failed to sync with Google Calendar.');
    });

    it('discards a consent that completes after logout', async () => {
        const { result } = renderHook(() => useGoogleCalendarSync());

        act(() => result.current.addEvent(EVENT, DETAILS));
        clearGoogleCalendarSession();
        await grant();

        expect(mockedUpsert).not.toHaveBeenCalled();
        expect(getCachedGoogleCalendarToken()).toBeNull();
    });

    it('enables auto-sync only after consent is granted', async () => {
        const { result } = renderHook(() => useGoogleCalendarSync());

        act(() => result.current.enableAutoSync());
        expect(result.current.isAutoSyncEnabled).toBe(false);

        await grant();
        expect(result.current.isAutoSyncEnabled).toBe(true);

        act(() => result.current.disableAutoSync());
        expect(result.current.isAutoSyncEnabled).toBe(false);
    });

    it('announces removal only when an event was removed', async () => {
        cacheGoogleCalendarToken('google-token', 3600);
        mockedDelete.mockResolvedValueOnce(false).mockResolvedValueOnce(true);
        const { result } = renderHook(() => useGoogleCalendarSync());

        act(() => result.current.removeEvent(EVENT.id));
        await flush();
        expect(toast.success).not.toHaveBeenCalled();

        act(() => result.current.removeEvent(EVENT.id));
        await flush();
        expect(toast.success).toHaveBeenCalledWith('Removed from Google Calendar.');
    });
});
