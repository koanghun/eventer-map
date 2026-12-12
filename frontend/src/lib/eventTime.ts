/**
 * Events take place in Japan, so their dates and times are always read and written in Japan time,
 * whatever the browser's time zone. The backend derives `Event.date` the same way.
 */
export const EVENT_TIME_ZONE = 'Asia/Tokyo';

const OFFSET = '+09:00'; // Japan has no daylight saving time.
const OFFSET_MS = 9 * 60 * 60 * 1000;

function toJapanIso(iso: string): string {
    const ms = new Date(iso).getTime();
    return Number.isNaN(ms) ? '' : new Date(ms + OFFSET_MS).toISOString();
}

/** Japan date of an instant as yyyy-MM-dd, or '' if it cannot be parsed. */
export function toEventDateStr(iso: string): string {
    return toJapanIso(iso).slice(0, 10);
}

/** Japan time of an instant as HH:mm, or '' if it cannot be parsed. */
export function toEventTimeStr(iso: string): string {
    return toJapanIso(iso).slice(11, 16);
}

/** Instant of a Japan date (yyyy-MM-dd) and time (HH:mm). */
export function parseEventDateTime(date: string, time = '00:00'): Date {
    return new Date(`${date}T${time}:00${OFFSET}`);
}
