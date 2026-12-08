import {
    GoogleCalendarAuthError,
    buildCalendarEventBody,
    cacheGoogleCalendarToken,
    clearGoogleCalendarSession,
    deleteCalendarEvent,
    getCachedGoogleCalendarToken,
    toCalendarEventId,
    upsertCalendarEvent,
} from './googleCalendar';

const EVENT_ID = '3F2504E0-4F89-11D3-9A0C-0305E82C3301';
const DETAILS = { venueName: 'Zepp Haneda', address: 'Tokyo, Ota, Haneda Airport 1-1-4', url: 'https://example.com/e/1' };

describe('toCalendarEventId', () => {
    it('produces a base32hex id that is stable per event', () => {
        const id = toCalendarEventId(EVENT_ID);
        expect(id).toBe('em3f2504e04f8911d39a0c0305e82c3301');
        expect(id).toMatch(/^[a-v0-9]{5,1024}$/);
    });
});

describe('buildCalendarEventBody', () => {
    it('uses start and end times for a timed event', () => {
        const body = buildCalendarEventBody(
            {
                id: EVENT_ID,
                title: 'Live',
                date: '2026-12-24',
                startTime: '2026-12-24T18:00:00+09:00',
                endTime: '2026-12-24T21:00:00+09:00',
            },
            DETAILS
        );
        expect(body).toMatchObject({
            summary: 'Live',
            location: DETAILS.address,
            description: `Zepp Haneda\n${DETAILS.url}`,
            start: { dateTime: '2026-12-24T18:00:00+09:00' },
            end: { dateTime: '2026-12-24T21:00:00+09:00' },
        });
    });

    it('ends at the start time when the end time is missing', () => {
        const body = buildCalendarEventBody(
            { id: EVENT_ID, date: '2026-12-24', startTime: '2026-12-24T18:00:00+09:00' },
            DETAILS
        );
        expect(body?.end).toEqual({ dateTime: '2026-12-24T18:00:00+09:00' });
    });

    it('makes an all-day event when the time is unspecified', () => {
        const body = buildCalendarEventBody(
            { id: EVENT_ID, date: '2026-12-31', startTime: '2026-12-31T23:59:59+09:00' },
            DETAILS
        );
        expect(body?.start).toEqual({ date: '2026-12-31' });
        expect(body?.end).toEqual({ date: '2027-01-01' });
    });

    it('spans the whole period with an exclusive end date', () => {
        const body = buildCalendarEventBody(
            {
                id: EVENT_ID,
                eventType: 'PERIOD',
                date: '2026-12-01',
                endDate: '2026-12-10',
                startTime: '2026-12-01T10:00:00+09:00',
            },
            { url: DETAILS.url }
        );
        expect(body?.start).toEqual({ date: '2026-12-01' });
        expect(body?.end).toEqual({ date: '2026-12-11' });
        expect(body).not.toHaveProperty('location');
    });

    it('falls back to the venue name when the address is missing', () => {
        const body = buildCalendarEventBody(
            { id: EVENT_ID, date: '2026-12-24' },
            { venueName: 'Zepp Haneda', url: DETAILS.url }
        );
        expect(body).toMatchObject({ location: 'Zepp Haneda', description: DETAILS.url });
    });

    it('returns null without a date', () => {
        expect(buildCalendarEventBody({ id: EVENT_ID }, DETAILS)).toBeNull();
    });
});

describe('Calendar API calls', () => {
    const fetchMock = jest.fn();
    const body = buildCalendarEventBody({ id: EVENT_ID, date: '2026-12-24' }, DETAILS)!;
    const CALENDAR_ID = 'abc@group.calendar.google.com';
    const encodedEvents = `/calendars/${encodeURIComponent(CALENDAR_ID)}/events`;

    beforeEach(() => {
        clearGoogleCalendarSession();
        fetchMock.mockReset();
        global.fetch = fetchMock;
    });

    const respond = (status: number, json: unknown = {}) =>
        Promise.resolve({ ok: status < 300, status, json: () => Promise.resolve(json) } as Response);
    const listing = (items: unknown[], nextPageToken?: string) => respond(200, { items, nextPageToken });
    const ownCalendar = {
        id: CALENDAR_ID,
        summary: 'Eventer Map',
        description: 'Events you attend on Eventer Map',
    };
    const call = (n: number) => ({ url: fetchMock.mock.calls[n][0] as string, init: fetchMock.mock.calls[n][1] });

    it('finds the Eventer Map calendar across pages and reuses it', async () => {
        fetchMock
            .mockReturnValueOnce(listing([{ id: 'other', summary: 'Eventer Map' }], 'next'))
            .mockReturnValueOnce(listing([ownCalendar]))
            .mockReturnValueOnce(respond(200))
            .mockReturnValueOnce(respond(200));

        await upsertCalendarEvent('token', body);
        await upsertCalendarEvent('token', body);

        expect(call(0).url).toMatch(/\/users\/me\/calendarList\?.*minAccessRole=owner/);
        expect(call(1).url).toMatch(/pageToken=next/);
        expect(call(2).url).toMatch(new RegExp(`${encodedEvents}/${body.id}$`));
        expect(call(2).init).toMatchObject({ method: 'PUT', headers: { Authorization: 'Bearer token' } });
        expect(call(3).init).toMatchObject({ method: 'PUT' });
        expect(fetchMock).toHaveBeenCalledTimes(4);
    });

    it('creates the calendar and inserts the event on first use', async () => {
        fetchMock
            .mockReturnValueOnce(listing([]))
            .mockReturnValueOnce(respond(200, { id: CALENDAR_ID }))
            .mockReturnValueOnce(respond(404))
            .mockReturnValueOnce(respond(200));

        await upsertCalendarEvent('token', body);

        expect(call(1).url).toMatch(/\/calendars$/);
        expect(JSON.parse(call(1).init.body)).toMatchObject({ summary: 'Eventer Map' });
        expect(call(3).url).toMatch(new RegExp(`${encodedEvents}$`));
        expect(call(3).init).toMatchObject({ method: 'POST' });
    });

    it('recreates the calendar once when the cached one was deleted', async () => {
        fetchMock
            .mockReturnValueOnce(listing([ownCalendar]))
            .mockReturnValueOnce(respond(404))
            .mockReturnValueOnce(respond(404))
            .mockReturnValueOnce(listing([]))
            .mockReturnValueOnce(respond(200, { id: 'new-calendar' }))
            .mockReturnValueOnce(respond(200));

        await upsertCalendarEvent('token', body);

        expect(call(5).url).toMatch(/\/calendars\/new-calendar\/events\//);
    });

    it('reports an expired token as an auth error', async () => {
        fetchMock.mockReturnValueOnce(respond(401));
        await expect(upsertCalendarEvent('token', body)).rejects.toBeInstanceOf(GoogleCalendarAuthError);
    });

    it('creates only one calendar when two upserts race on first use', async () => {
        fetchMock.mockImplementation((url: string, init: RequestInit) => {
            if (url.includes('/calendarList')) return listing([]);
            if (url.endsWith('/calendars')) return respond(200, { id: CALENDAR_ID });
            return respond(init.method === 'PUT' ? 404 : 200);
        });

        await Promise.all([upsertCalendarEvent('token', body), upsertCalendarEvent('token', body)]);

        const creations = fetchMock.mock.calls.filter(([url]) => (url as string).endsWith('/calendars'));
        expect(creations).toHaveLength(1);
    });

    it('does not treat a rate-limit 403 as an auth error', async () => {
        fetchMock.mockReturnValueOnce(
            respond(403, { error: { errors: [{ reason: 'rateLimitExceeded' }] } })
        );
        const result = upsertCalendarEvent('token', body);
        await expect(result).rejects.toThrow('rateLimitExceeded');
        await expect(result).rejects.not.toBeInstanceOf(GoogleCalendarAuthError);
    });

    it('treats a permission 403 as an auth error', async () => {
        fetchMock.mockReturnValueOnce(
            respond(403, { error: { errors: [{ reason: 'insufficientPermissions' }] } })
        );
        await expect(upsertCalendarEvent('token', body)).rejects.toBeInstanceOf(GoogleCalendarAuthError);
    });

    it('reports whether an event was removed', async () => {
        fetchMock
            .mockReturnValueOnce(listing([ownCalendar]))
            .mockReturnValueOnce(respond(204))
            .mockReturnValueOnce(respond(410));
        await expect(deleteCalendarEvent('token', EVENT_ID)).resolves.toBe(true);
        await expect(deleteCalendarEvent('token', EVENT_ID)).resolves.toBe(false);
        expect(call(1).init).toMatchObject({ method: 'DELETE' });
    });

    it('does not create a calendar just to delete from it', async () => {
        fetchMock.mockReturnValueOnce(listing([]));
        await expect(deleteCalendarEvent('token', EVENT_ID)).resolves.toBe(false);
        expect(fetchMock).toHaveBeenCalledTimes(1);
    });
});

describe('token cache', () => {
    afterEach(() => clearGoogleCalendarSession());

    it('returns the token until shortly before it expires', () => {
        cacheGoogleCalendarToken('fresh', 3600);
        expect(getCachedGoogleCalendarToken()).toBe('fresh');
        cacheGoogleCalendarToken('stale', 30);
        expect(getCachedGoogleCalendarToken()).toBeNull();
    });

    it('is emptied on clear', () => {
        cacheGoogleCalendarToken('fresh', 3600);
        clearGoogleCalendarSession();
        expect(getCachedGoogleCalendarToken()).toBeNull();
    });
});
