import { getMascotPosition } from './mascot';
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
