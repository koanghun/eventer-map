import {
    compareEventPriority,
    getUltraOrangeCount,
    getUltraOrangeDuration,
    getUltraOrangeGlowStyle,
    getUltraOrangeIntensity,
    getUltraOrangeZIndex,
} from './ultraOrange';

describe('compareEventPriority', () => {
    it('ranks ultra orange above attendee count, then attendees, then earlier start', () => {
        const events = [
            { id: 'popular', attendeeCount: 500, startTime: '2026-12-02T10:00:00Z' },
            { id: 'small-orange', ultraOrangeCount: 1, attendeeCount: 0, startTime: '2026-12-03T10:00:00Z' },
            { id: 'big-orange', ultraOrangeCount: 20, attendeeCount: 0, startTime: '2026-12-04T10:00:00Z' },
            { id: 'later-popular', attendeeCount: 500, startTime: '2026-12-05T10:00:00Z' },
            { id: 'quiet', attendeeCount: 1, startTime: '2026-12-01T10:00:00Z' },
        ];
        expect([...events].sort(compareEventPriority).map((e) => e.id)).toEqual([
            'big-orange',
            'small-orange',
            'popular',
            'later-popular',
            'quiet',
        ]);
    });
});

describe('ultra orange glow', () => {
    it('treats an expired effect as inactive even before the server refetches', () => {
        const now = Date.parse('2026-12-01T12:00:00Z');
        expect(getUltraOrangeCount({ ultraOrangeCount: 5, ultraOrangeExpiresAt: '2026-12-01T12:10:00Z' }, now)).toBe(5);
        expect(getUltraOrangeCount({ ultraOrangeCount: 5, ultraOrangeExpiresAt: '2026-12-01T11:59:59Z' }, now)).toBe(0);
        expect(getUltraOrangeCount({ ultraOrangeCount: 5 }, now)).toBe(5);
    });

    it('treats missing or non-positive counts as inactive', () => {
        expect(getUltraOrangeCount(undefined)).toBe(0);
        expect(getUltraOrangeCount({ ultraOrangeCount: -3 })).toBe(0);
        expect(getUltraOrangeIntensity(0)).toBe(0);
        expect(getUltraOrangeGlowStyle(0)).toBeUndefined();
        expect(getUltraOrangeZIndex(0)).toBeUndefined();
    });

    it('gets brighter with more oranges and caps at 100', () => {
        const levels = [1, 5, 20, 100].map(getUltraOrangeIntensity);
        levels.slice(1).forEach((v, i) => expect(v).toBeGreaterThan(levels[i]));
        expect(getUltraOrangeIntensity(100)).toBe(1);
        expect(getUltraOrangeIntensity(5000)).toBe(1);
        expect(getUltraOrangeGlowStyle(1)?.boxShadow).toContain('rgba(255, 140, 0');
    });

    it('stacks markers with more oranges on top', () => {
        expect(getUltraOrangeZIndex(10)!).toBeGreaterThan(getUltraOrangeZIndex(3)!);
    });
});

describe('getUltraOrangeDuration', () => {
    it('adds 10 minutes per UO', () => {
        expect(getUltraOrangeDuration(1)).toEqual({ hours: 0, minutes: 10 });
        expect(getUltraOrangeDuration(6)).toEqual({ hours: 1, minutes: 0 });
        expect(getUltraOrangeDuration(10)).toEqual({ hours: 1, minutes: 40 });
        expect(getUltraOrangeDuration(100)).toEqual({ hours: 16, minutes: 40 });
    });
});
