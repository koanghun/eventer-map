import { isValidEventTime } from './utils';

// app.created: only calendars this app creates; calendarlist.readonly: find that calendar again from another device.
export const GOOGLE_CALENDAR_SCOPES = [
    'https://www.googleapis.com/auth/calendar.app.created',
    'https://www.googleapis.com/auth/calendar.calendarlist.readonly',
];
const API_URL = 'https://www.googleapis.com/calendar/v3';
export const EVENTER_MAP_CALENDAR_SUMMARY = 'Eventer Map';
const EVENTER_MAP_CALENDAR_DESCRIPTION = 'Events you attend on Eventer Map';

export interface CalendarEventSource {
    id: string;
    title?: string;
    eventType?: string;
    date?: string;
    endDate?: string;
    startTime?: string;
    endTime?: string;
}

interface CalendarEventDetails {
    venueName?: string;
    address?: string;
    url: string;
}

type CalendarTime = { date: string } | { dateTime: string };

export interface CalendarEventBody {
    id: string;
    status: 'confirmed';
    summary: string;
    location?: string;
    description: string;
    start: CalendarTime;
    end: CalendarTime;
    source: { title: string; url: string };
}

export class GoogleCalendarAuthError extends Error {}

const TOKEN_EXPIRY_MARGIN_MS = 60 * 1000;

// Calendar access token and calendar id live only in memory, like the app's own access token.
let cachedToken: { value: string; expiresAt: number } | null = null;
let cachedCalendarId: string | null = null;
let pendingLookup: Promise<string | null> | null = null;
let pendingCreate: Promise<string> | null = null;
// Bumped on logout so a consent popup that resolves afterwards is discarded.
let sessionEpoch = 0;

export function getGoogleCalendarSessionEpoch(): number {
    return sessionEpoch;
}

export function cacheGoogleCalendarToken(value: string, expiresInSeconds: number): void {
    cachedToken = { value, expiresAt: Date.now() + expiresInSeconds * 1000 };
}

export function getCachedGoogleCalendarToken(): string | null {
    if (!cachedToken || cachedToken.expiresAt - TOKEN_EXPIRY_MARGIN_MS <= Date.now()) return null;
    return cachedToken.value;
}

export function clearGoogleCalendarSession(): void {
    cachedToken = null;
    cachedCalendarId = null;
    pendingLookup = null;
    pendingCreate = null;
    sessionEpoch += 1;
}

/** Calendar 이벤트 ID는 base32hex(a-v, 0-9)만 허용: UUID의 16진수로 결정적 ID를 만들어 재등록·삭제를 멱등하게 한다. */
export function toCalendarEventId(eventId: string): string {
    return `em${eventId.replace(/-/g, '').toLowerCase()}`;
}

function nextDay(date: string): string {
    const d = new Date(`${date}T00:00:00Z`);
    d.setUTCDate(d.getUTCDate() + 1);
    return d.toISOString().slice(0, 10);
}

/**
 * 기간 이벤트나 시각 미지정(초=59) 이벤트는 종일 일정, 그 외는 시작~종료 시각 일정으로 만든다.
 * location은 주소만 둔다: iOS 캘린더는 CalDAV로 받은 문자열을 지오코딩하므로 장소명이 섞이면 지도 위치로 인식하지 못한다.
 */
export function buildCalendarEventBody(
    event: CalendarEventSource,
    { venueName, address, url }: CalendarEventDetails
): CalendarEventBody | null {
    if (!event.date) return null;

    let start: CalendarTime;
    let end: CalendarTime;
    if (event.eventType !== 'PERIOD' && isValidEventTime(event.startTime)) {
        const endsAfterStart =
            isValidEventTime(event.endTime) &&
            new Date(event.endTime).getTime() > new Date(event.startTime).getTime();
        start = { dateTime: event.startTime };
        end = { dateTime: endsAfterStart ? event.endTime! : event.startTime };
    } else {
        start = { date: event.date };
        end = { date: nextDay(event.endDate && event.endDate >= event.date ? event.endDate : event.date) };
    }

    return {
        id: toCalendarEventId(event.id),
        status: 'confirmed',
        summary: event.title ?? '',
        ...(address || venueName ? { location: address || venueName } : {}),
        description: address && venueName ? `${venueName}\n${url}` : url,
        start,
        end,
        source: { title: 'Eventer Map', url },
    };
}

async function calendarFetch(token: string, url: string, init: RequestInit): Promise<Response> {
    const res = await fetch(url, {
        ...init,
        headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json' },
    });
    if (res.status === 401) throw new GoogleCalendarAuthError('Google Calendar 401');
    if (res.status === 403) {
        const reason = await res
            .json()
            .then((body: { error?: { errors?: { reason?: string }[] } }) => body.error?.errors?.[0]?.reason)
            .catch(() => undefined);
        if (reason === 'rateLimitExceeded' || reason === 'userRateLimitExceeded') {
            throw new Error(`Google Calendar 403 ${reason}`);
        }
        throw new GoogleCalendarAuthError('Google Calendar 403');
    }
    return res;
}

interface CalendarListPage {
    items?: { id: string; summary?: string; description?: string }[];
    nextPageToken?: string;
}

async function findEventerMapCalendarId(token: string): Promise<string | null> {
    let pageToken: string | undefined;
    do {
        const params = new URLSearchParams({ minAccessRole: 'owner', maxResults: '250' });
        if (pageToken) params.set('pageToken', pageToken);
        const res = await calendarFetch(token, `${API_URL}/users/me/calendarList?${params}`, { method: 'GET' });
        if (!res.ok) throw new Error(`Google Calendar list ${res.status}`);
        const page: CalendarListPage = await res.json();
        const found = page.items?.find(
            (c) =>
                c.summary === EVENTER_MAP_CALENDAR_SUMMARY &&
                c.description === EVENTER_MAP_CALENDAR_DESCRIPTION
        );
        if (found) return found.id;
        pageToken = page.nextPageToken;
    } while (pageToken);
    return null;
}

async function createEventerMapCalendar(token: string): Promise<string> {
    const res = await calendarFetch(token, `${API_URL}/calendars`, {
        method: 'POST',
        body: JSON.stringify({
            summary: EVENTER_MAP_CALENDAR_SUMMARY,
            description: EVENTER_MAP_CALENDAR_DESCRIPTION,
            timeZone: Intl.DateTimeFormat().resolvedOptions().timeZone,
        }),
    });
    if (!res.ok) throw new Error(`Google Calendar create calendar ${res.status}`);
    const calendar: { id: string } = await res.json();
    return calendar.id;
}

/** Concurrent callers share one lookup and one creation, so a double click cannot make two calendars. */
async function resolveCalendarId(token: string, create: boolean): Promise<string | null> {
    if (cachedCalendarId) return cachedCalendarId;
    pendingLookup ??= findEventerMapCalendarId(token).finally(() => {
        pendingLookup = null;
    });
    const found = await pendingLookup;
    if (found) return (cachedCalendarId = found);
    if (cachedCalendarId || !create) return cachedCalendarId;
    pendingCreate ??= createEventerMapCalendar(token).finally(() => {
        pendingCreate = null;
    });
    return (cachedCalendarId = await pendingCreate);
}

function eventsUrl(calendarId: string, eventId = ''): string {
    return `${API_URL}/calendars/${encodeURIComponent(calendarId)}/events${eventId ? `/${eventId}` : ''}`;
}

/** Eventer Map 캘린더의 같은 ID 일정(삭제된 일정 포함)을 덮어써 복원하고, 없으면 새로 만든다. 캘린더가 지워졌으면 다시 만든다. */
export async function upsertCalendarEvent(token: string, body: CalendarEventBody): Promise<void> {
    for (let attempt = 0; attempt < 2; attempt++) {
        const calendarId = (await resolveCalendarId(token, true))!;
        const updated = await calendarFetch(token, eventsUrl(calendarId, body.id), {
            method: 'PUT',
            body: JSON.stringify(body),
        });
        if (updated.ok) return;
        if (updated.status !== 404) throw new Error(`Google Calendar update ${updated.status}`);

        const created = await calendarFetch(token, eventsUrl(calendarId), {
            method: 'POST',
            body: JSON.stringify(body),
        });
        if (created.ok) return;
        if (created.status !== 404) throw new Error(`Google Calendar insert ${created.status}`);
        cachedCalendarId = null;
    }
    throw new Error('Google Calendar calendar not found');
}

/** Resolves to whether an event was actually removed. */
export async function deleteCalendarEvent(token: string, eventId: string): Promise<boolean> {
    const calendarId = await resolveCalendarId(token, false);
    if (!calendarId) return false;
    const res = await calendarFetch(token, eventsUrl(calendarId, toCalendarEventId(eventId)), {
        method: 'DELETE',
    });
    if (res.ok) return true;
    if (res.status === 404 || res.status === 410) return false;
    throw new Error(`Google Calendar delete ${res.status}`);
}
