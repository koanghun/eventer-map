import { reverseGeocode, searchPlaces } from './placeSearch';

const photonResponse = (features: unknown[]) => ({ ok: true, json: async () => ({ features }) });

const budokan = {
    geometry: { coordinates: [139.7498704, 35.6933554] },
    properties: {
        osm_type: 'W',
        osm_id: 43896730,
        name: '日本武道館',
        street: '北の丸公園',
        housenumber: '2-3',
        district: '千代田区',
        city: '千代田区',
        state: '東京都',
        country: '日本',
    },
};

describe('placeSearch', () => {
    const originalFetch = global.fetch;
    afterEach(() => {
        global.fetch = originalFetch;
    });

    it('searches Photon (OpenStreetMap) and maps features, de-duplicating repeated address parts', async () => {
        const fetchMock = jest.fn().mockResolvedValue(photonResponse([budokan]));
        global.fetch = fetchMock as unknown as typeof fetch;

        const results = await searchPlaces('日本武道館', 'ja');

        expect(results).toEqual([
            {
                id: 'W43896730',
                name: '日本武道館',
                address: '日本 東京都 千代田区 北の丸公園 2-3',
                lat: 35.693355,
                lng: 139.74987,
            },
        ]);
        const url = new URL(String(fetchMock.mock.calls[0][0]));
        expect(url.origin + url.pathname).toBe('https://photon.komoot.io/api/');
        expect(url.searchParams.get('q')).toBe('日本武道館');
        // Photon only supports default/de/en/fr: other app languages use local names
        expect(url.searchParams.has('lang')).toBe(false);
    });

    it('requests English names for the English UI and orders the address small-to-large', async () => {
        const fetchMock = jest.fn().mockResolvedValue(
            photonResponse([{ ...budokan, properties: { ...budokan.properties, name: 'Nippon Budokan', state: 'Tokyo', country: 'Japan', city: 'Chiyoda', district: 'Chiyoda' } }])
        );
        global.fetch = fetchMock as unknown as typeof fetch;

        const [result] = await searchPlaces('Budokan', 'en');

        expect(new URL(String(fetchMock.mock.calls[0][0])).searchParams.get('lang')).toBe('en');
        expect(result.address).toBe('北の丸公園 2-3, Chiyoda, Tokyo, Japan');
    });

    it('retries with the NFKC-normalized query when the raw query has no results', async () => {
        const fetchMock = jest
            .fn()
            .mockResolvedValueOnce(photonResponse([]))
            .mockResolvedValueOnce(photonResponse([{ ...budokan, properties: { ...budokan.properties, name: 'Kアリーナ横浜' } }]));
        global.fetch = fetchMock as unknown as typeof fetch;

        const results = await searchPlaces('Ｋアリーナ横浜', 'ja');

        expect(results.map((r) => r.name)).toEqual(['Kアリーナ横浜']);
        expect(new URL(String(fetchMock.mock.calls[1][0])).searchParams.get('q')).toBe('Kアリーナ横浜');
    });

    it('throws on Photon errors so the UI can show the search error state', async () => {
        global.fetch = jest.fn().mockResolvedValue({ ok: false, status: 503 }) as unknown as typeof fetch;
        await expect(searchPlaces('Budokan', 'ko')).rejects.toThrow('503');
    });

    it('reverse geocodes with Nominatim in the app language and returns null on failure', async () => {
        const fetchMock = jest
            .fn()
            .mockResolvedValueOnce({ ok: true, json: async () => ({ display_name: '서울특별시 송파구' }) })
            .mockResolvedValueOnce({ ok: false, status: 500 });
        global.fetch = fetchMock as unknown as typeof fetch;

        await expect(reverseGeocode(37.519, 127.127, 'ko')).resolves.toBe('서울특별시 송파구');
        expect(String(fetchMock.mock.calls[0][0])).toContain('nominatim.openstreetmap.org/reverse');
        expect(fetchMock.mock.calls[0][1]).toEqual({ headers: { 'Accept-Language': 'ko' } });

        await expect(reverseGeocode(37.519, 127.127, 'ko')).resolves.toBeNull();
    });
});
