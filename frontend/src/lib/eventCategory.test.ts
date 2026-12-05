import { parseCategoryParam, serializeCategoryParam, toEventCategory } from './eventCategory';

describe('eventCategory', () => {
    it('parses, dedupes and orders the URL param while dropping unknown values', () => {
        expect(parseCategoryParam('MUSICAL,LIVE,GAME,LIVE')).toEqual(['LIVE', 'MUSICAL']);
        expect(parseCategoryParam(null)).toEqual([]);
        expect(parseCategoryParam('')).toEqual([]);
    });

    it('serializes in enum order and clears the param when empty', () => {
        expect(serializeCategoryParam(['PLAY', 'LIVE'])).toBe('LIVE,PLAY');
        expect(serializeCategoryParam([])).toBeNull();
    });

    it('falls back to OTHER for missing or unknown categories', () => {
        expect(toEventCategory('FESTIVAL')).toBe('FESTIVAL');
        expect(toEventCategory(undefined)).toBe('OTHER');
        expect(toEventCategory('GAME')).toBe('OTHER');
    });
});
