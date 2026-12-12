import { enUS, ja, ko, zhCN } from 'date-fns/locale';
import {
    formatEventPeriod,
    formatEventTimeRange,
    getDateFnsLocale,
    getSafeExternalUrl,
    getSafeImageUrl,
    isValidEventTime,
} from './utils';

describe('utils', () => {
    describe('getDateFnsLocale', () => {
        it.each([
            ['ko', ko],
            ['ja', ja],
            ['en', enUS],
            ['zh', zhCN],
            ['en-US', enUS],
            ['ja-JP', ja],
            ['zh-CN', zhCN],
            ['KO-kr', ko],
        ])('resolves %s to the matching date-fns locale', (lang, expected) => {
            expect(getDateFnsLocale(lang)).toBe(expected);
        });

        it('falls back to ko for undefined, empty, or unknown language tags', () => {
            expect(getDateFnsLocale(undefined)).toBe(ko);
            expect(getDateFnsLocale('')).toBe(ko);
            expect(getDateFnsLocale('fr-FR')).toBe(ko);
        });
    });

    describe('isValidEventTime', () => {
        it('accepts valid ISO timestamps whose seconds are not 59', () => {
            expect(isValidEventTime('2026-08-15T09:30:00Z')).toBe(true);
        });

        it('rejects empty, invalid, or :59 sentinel timestamps', () => {
            expect(isValidEventTime(undefined)).toBe(false);
            expect(isValidEventTime(null)).toBe(false);
            expect(isValidEventTime('not-a-date')).toBe(false);
            expect(isValidEventTime('2026-08-15T00:00:59Z')).toBe(false);
        });
    });

    describe('formatEventTimeRange', () => {
        it('formats start with date+time and end as time-only when both are valid', () => {
            const result = formatEventTimeRange(
                {
                    date: '2026-08-15',
                    startTime: '2026-08-15T09:00:00Z',
                    endTime: '2026-08-15T12:00:00Z',
                },
                'en-US',
                true
            );

            expect(result.formattedDate).toContain('2026');
            expect(result.formattedStart).toContain('2026');
            expect(result.formattedEnd).not.toBeNull();
            expect(result.formattedEnd).not.toContain('2026');
        });

        it('formats end with date+time when startTime is missing or TBD (:59 sentinel)', () => {
            const result = formatEventTimeRange(
                {
                    date: '2026-08-15',
                    startTime: '2026-08-15T00:00:59Z',
                    endTime: '2026-08-15T12:00:00Z',
                },
                'en-US',
                true
            );

            expect(result.formattedStart).toBeNull();
            expect(result.formattedEnd).toContain('2026');
            expect(result.formattedDate).toContain('2026');
        });

        it('returns date only when both startTime and endTime are absent or sentinel', () => {
            const result = formatEventTimeRange(
                {
                    date: '2026-08-15',
                    startTime: '2026-08-15T00:00:59Z',
                    endTime: '2026-08-15T00:00:59Z',
                },
                'en-US',
                false
            );

            expect(result.formattedStart).toBeNull();
            expect(result.formattedEnd).toBeNull();
            expect(result.formattedDate).not.toBeNull();
            expect(result.formattedDate).not.toContain('2026');
        });

        it('returns all nulls for null or undefined events', () => {
            expect(formatEventTimeRange(null, 'ko')).toEqual({
                formattedDate: null,
                formattedStart: null,
                formattedEnd: null,
            });
            expect(formatEventTimeRange(undefined, 'ko')).toEqual({
                formattedDate: null,
                formattedStart: null,
                formattedEnd: null,
            });
        });
    });

    it('formats event dates and times in Japan time whatever the browser time zone', () => {
        // 08:30 on Dec 2 in Japan
        const event = { date: '2026-12-02', startTime: '2026-12-01T23:30:00Z', endTime: '2026-12-02T01:00:00Z' };
        const { formattedDate, formattedStart, formattedEnd } = formatEventTimeRange(event, 'ja', true);
        expect(formattedDate).toBe('2026年12月2日');
        expect(formattedStart).toBe('2026年12月2日 08:30');
        expect(formattedEnd).toBe('10:00');
    });

    describe('formatEventPeriod', () => {
        it('returns null for single events', () => {
            expect(formatEventPeriod({ eventType: 'SINGLE', date: '2026-12-01' }, 'en')).toBeNull();
            expect(formatEventPeriod({ date: '2026-12-01' }, 'en')).toBeNull();
        });

        it('formats the date range and daily hours of period events', () => {
            const period = formatEventPeriod(
                {
                    eventType: 'PERIOD',
                    date: '2026-12-01',
                    endDate: '2026-12-25',
                    startTime: '2026-12-01T11:00:00+09:00',
                    endTime: '2026-12-25T20:00:00+09:00',
                },
                'en',
                false
            );
            expect(period?.dateRange).toBe('Dec 1 ~ Dec 25');
            expect(period?.hours).toMatch(/11:00 AM–08:00 PM/);
        });

        it('omits hours when opening and closing times are unset', () => {
            const period = formatEventPeriod(
                { eventType: 'PERIOD', date: '2026-12-01', endDate: '2026-12-25', endTime: '2026-12-25T23:59:59+09:00' },
                'en',
                false
            );
            expect(period).toEqual({ dateRange: 'Dec 1 ~ Dec 25', hours: null });
        });
    });

    describe('getSafeExternalUrl', () => {
        it('allows http and https URLs and rejects unsafe schemes', () => {
            expect(getSafeExternalUrl('https://example.com/events')).toBe('https://example.com/events');
            expect(getSafeExternalUrl('http://example.com')).toBe('http://example.com/');
            expect(getSafeExternalUrl(['javascript', 'alert(1)'].join(':'))).toBeNull();
            expect(getSafeExternalUrl('data:text/html,hi')).toBeNull();
            expect(getSafeExternalUrl('   ')).toBeNull();
        });
    });

    describe('getSafeImageUrl', () => {
        it('resolves same-origin paths and keeps absolute URL validation', () => {
            expect(getSafeImageUrl('/artists/profiles/a.jpg')).toBe(`${window.location.origin}/artists/profiles/a.jpg`);
            expect(getSafeImageUrl('https://cdn.example.com/a.jpg')).toBe('https://cdn.example.com/a.jpg');
            expect(getSafeImageUrl(['javascript', 'alert(1)'].join(':'))).toBeNull();
            expect(getSafeImageUrl('artists/profiles/a.jpg')).toBeNull();
            expect(getSafeImageUrl('/\\evil.example/a.jpg')).toBeNull();
            expect(getSafeImageUrl(null)).toBeNull();
        });
    });
});
