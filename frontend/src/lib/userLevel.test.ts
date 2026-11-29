import { levelProgressPercent, levelTier } from './userLevel';

describe('levelTier', () => {
    it.each([
        [1, 'bronze'], [4, 'bronze'], [5, 'green'], [9, 'green'], [10, 'blue'], [19, 'blue'],
        [20, 'purple'], [29, 'purple'], [30, 'orange'], [49, 'orange'], [50, 'red'], [120, 'red'],
    ])('level %i → %s', (level, tier) => {
        expect(levelTier(level)).toBe(tier);
    });
});

describe('levelProgressPercent', () => {
    it('computes progress within the current level band', () => {
        expect(levelProgressPercent(50, 50, 150)).toBe(0);
        expect(levelProgressPercent(100, 50, 150)).toBe(50);
        expect(levelProgressPercent(150, 50, 150)).toBe(100);
    });
    it('guards against a degenerate band', () => {
        expect(levelProgressPercent(10, 10, 10)).toBe(100);
    });
});
