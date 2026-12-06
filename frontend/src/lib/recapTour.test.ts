import { type TourPoint, easeInOut, tourPath, tourPosition, visitedCount } from './recapTour';

const points: TourPoint[] = [
    [0, 0],
    [10, 20],
    [20, 0],
];

describe('recapTour', () => {
    it('eases from 0 to 1 symmetrically', () => {
        expect(easeInOut(0)).toBe(0);
        expect(easeInOut(0.5)).toBe(0.5);
        expect(easeInOut(1)).toBe(1);
    });

    it('stays on the first stop and clamps progress outside 0..1', () => {
        expect(tourPosition(points, 0, 0.3)).toEqual([0, 0]);
        expect(tourPosition(points, 1, -1)).toEqual([0, 0]);
        expect(tourPosition(points, 1, 2)).toEqual([10, 20]);
        expect(tourPosition(points, 2, 0.5)).toEqual([15, 10]);
    });

    it('builds the path through arrived stops up to the avatar', () => {
        expect(tourPath(points, 0, 0)).toEqual([[0, 0]]);
        expect(tourPath(points, 2, 0.5)).toEqual([[0, 0], [10, 20], [15, 10]]);
    });

    it('marks the current stop as visited only after arrival', () => {
        expect(visitedCount(0, 0)).toBe(1);
        expect(visitedCount(2, 0.5)).toBe(2);
        expect(visitedCount(2, 1)).toBe(3);
    });
});
