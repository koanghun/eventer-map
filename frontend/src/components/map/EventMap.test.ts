import { getEventCoords } from './EventMap';

describe('getEventCoords', () => {
    it('returns lat/lng for valid event coordinates', () => {
        expect(getEventCoords({ latitude: 35.6762, longitude: 139.6503 })).toEqual({
            lat: 35.6762,
            lng: 139.6503,
        });
    });

    it('supports negative coordinates and single-axis zero coordinates', () => {
        expect(getEventCoords({ latitude: -33.8688, longitude: -151.2093 })).toEqual({
            lat: -33.8688,
            lng: -151.2093,
        });
        expect(getEventCoords({ latitude: 0, longitude: 139.6503 })).toEqual({
            lat: 0,
            lng: 139.6503,
        });
        expect(getEventCoords({ latitude: 51.5074, longitude: 0 })).toEqual({
            lat: 51.5074,
            lng: 0,
        });
    });

    it('returns null for Null Island (0, 0), missing values, or non-finite numbers', () => {
        expect(getEventCoords({ latitude: 0, longitude: 0 })).toBeNull();
        expect(getEventCoords({ latitude: 35.6762 })).toBeNull();
        expect(getEventCoords({ longitude: 139.6503 })).toBeNull();
        expect(getEventCoords({ latitude: Number.NaN, longitude: 139.6503 })).toBeNull();
        expect(getEventCoords({ latitude: 35.6762, longitude: Number.POSITIVE_INFINITY })).toBeNull();
        expect(getEventCoords(null)).toBeNull();
        expect(getEventCoords(undefined)).toBeNull();
    });
});
