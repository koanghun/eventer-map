import { GIF_WIDTH, MAX_GIF_STOPS, computeViewport, planFrames, sampleStopIndices } from './recapGif';

describe('planFrames', () => {
    const totalFrames = (stops: number) => {
        const { travel, dwell } = planFrames(stops);
        return dwell + (stops - 1) * (travel + dwell);
    };

    it('keeps a smooth animation for short recaps', () => {
        expect(planFrames(1)).toEqual({ travel: 6, dwell: 4 });
    });

    it('keeps at least one dwell frame per stop and stays within the frame budget', () => {
        for (const stops of [1, 2, 15, 30, 74, MAX_GIF_STOPS]) {
            expect(planFrames(stops).dwell).toBeGreaterThanOrEqual(1);
            expect(planFrames(stops).travel).toBeGreaterThanOrEqual(1);
            expect(totalFrames(stops)).toBeLessThanOrEqual(150);
        }
    });
});

describe('sampleStopIndices', () => {
    it('keeps every stop when under the limit', () => {
        expect(sampleStopIndices(3, MAX_GIF_STOPS)).toEqual([0, 1, 2]);
    });

    it('samples evenly, keeping the first and last stop, for a year of daily events', () => {
        const indices = sampleStopIndices(365, MAX_GIF_STOPS);
        expect(indices).toHaveLength(MAX_GIF_STOPS);
        expect(indices[0]).toBe(0);
        expect(indices[indices.length - 1]).toBe(364);
        expect(new Set(indices).size).toBe(indices.length);
        expect(indices.every((v, i) => i === 0 || v > indices[i - 1])).toBe(true);
    });
});

describe('computeViewport', () => {
    const project = (v: ReturnType<typeof computeViewport>, lat: number, lng: number) => [
        (lng - v.minLng) * v.lngScale,
        (v.maxLat - lat) * v.latScale,
    ];

    it('fits every stop inside the map area', () => {
        const stops = [
            { lat: 35.63, lng: 139.8 },
            { lat: 33.6, lng: 130.36 },
            { lat: 43.06, lng: 141.35 },
        ];
        const v = computeViewport(stops);
        for (const s of stops) {
            const [x, y] = project(v, s.lat, s.lng);
            expect(x).toBeGreaterThanOrEqual(0);
            expect(x).toBeLessThanOrEqual(GIF_WIDTH);
            expect(y).toBeGreaterThanOrEqual(0);
        }
    });

    it('keeps a minimum span for a single venue instead of zooming in infinitely', () => {
        const v = computeViewport([{ lat: 35.63, lng: 139.8 }]);
        expect(Number.isFinite(v.latScale)).toBe(true);
        expect(v.latScale).toBeLessThan(1000);
    });

    it('zooms in to the visited area so short trips are visible', () => {
        const tokyoArea = computeViewport([
            { lat: 35.63, lng: 139.8 },
            { lat: 35.89, lng: 139.63 },
            { lat: 35.51, lng: 139.62 },
        ]);
        const nationwide = computeViewport([
            { lat: 35.63, lng: 139.8 },
            { lat: 33.6, lng: 130.36 },
        ]);
        // 도쿄 근교만 다닌 경우 전국 범위보다 10배 이상 확대된다.
        expect(tokyoArea.latScale).toBeGreaterThan(nationwide.latScale * 10);
    });
});
