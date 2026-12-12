import { getMascotActivity, getMascotPosition } from './mascot';
import type { MascotLocation } from '../api/generated/model';

const trip = (from: [number, number], to: [number, number]): MascotLocation => ({
    from: { latitude: from[0], longitude: from[1] },
    to: { latitude: to[0], longitude: to[1] },
    departedAt: '2026-12-12T00:00:00Z',
    arrivesAt: '2026-12-12T02:00:00Z',
    displayName: 'イベマちゃん',
});
const HOUR = 60 * 60 * 1000;

describe('getMascotPosition', () => {
    it('moves evenly from the origin to the destination', () => {
        const location = trip([35, 139], [37, 141]);
        expect(getMascotPosition(location, 2 * HOUR)).toEqual({ lat: 35, lng: 139 });
        expect(getMascotPosition(location, HOUR)).toEqual({ lat: 36, lng: 140 });
        expect(getMascotPosition(location, 0)).toEqual({ lat: 37, lng: 141 });
    });

    it('stays at the origin when the client clock is behind the departure', () => {
        expect(getMascotPosition(trip([35, 139], [37, 141]), 3 * HOUR)).toEqual({ lat: 35, lng: 139 });
    });

    it('takes the short way across the date line', () => {
        const { lng } = getMascotPosition(trip([35, 170], [35, -170]), 0.5 * HOUR);
        expect(lng).toBeCloseTo(-175);
    });
});

describe('getMascotActivity', () => {
    const at = (jst: string) => Date.parse(`${jst}:00+09:00`);

    it('follows the trip while the bot is running', () => {
        const location = { ...trip([35, 139], [37, 141]), event: { id: 'evt-1', title: 'Big Show' } };
        const arrival = Date.parse(location.arrivesAt);
        expect(getMascotActivity(true, location, arrival - 1)).toBe('heading');
        expect(getMascotActivity(true, location, arrival)).toBe('staying');
        expect(getMascotActivity(true, { ...location, event: undefined }, arrival)).toBe('active');
        expect(getMascotActivity(true, undefined, arrival)).toBe('active');
    });

    it.each([
        // 2026-12-11은 금요일, 2026-12-12는 토요일
        ['2026-12-11T06:59', 'sleep'],
        ['2026-12-11T07:00', 'rest'],
        ['2026-12-11T08:00', 'study'],
        ['2026-12-11T15:59', 'study'],
        ['2026-12-11T16:00', 'job'],
        ['2026-12-11T20:59', 'job'],
        ['2026-12-11T21:00', 'sleep'],
        ['2026-12-12T00:00', 'sleep'],
        ['2026-12-12T08:00', 'rest'],
        ['2026-12-12T16:00', 'live'],
        ['2026-12-13T16:00', 'live'],
        ['2026-12-14T08:00', 'study'],
    ])('follows the Japanese timetable while the bot is off: %s is %s', (jst, activity) => {
        const location = { ...trip([35, 139], [37, 141]), event: { id: 'evt-1', title: 'Big Show' } };
        expect(getMascotActivity(false, location, at(jst))).toBe(activity);
    });
});
