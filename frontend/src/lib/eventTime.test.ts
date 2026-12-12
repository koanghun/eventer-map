import { parseEventDateTime, toEventDateStr, toEventTimeStr } from './eventTime';

describe('eventTime', () => {
    it('runs away from Japan time so that local-time regressions surface', () => {
        expect(new Date('2026-12-01T00:00:00Z').getTimezoneOffset()).not.toBe(-540);
    });

    it('reads and writes Japan time regardless of the browser time zone', () => {
        const iso = '2026-12-01T23:30:00.000Z'; // 08:30 on Dec 2 in Japan
        expect(toEventDateStr(iso)).toBe('2026-12-02');
        expect(toEventTimeStr(iso)).toBe('08:30');
        expect(parseEventDateTime('2026-12-02', '08:30').toISOString()).toBe(iso);
    });

    it('returns an empty string for unparsable input', () => {
        expect(toEventDateStr('nope')).toBe('');
        expect(toEventTimeStr('nope')).toBe('');
    });
});
