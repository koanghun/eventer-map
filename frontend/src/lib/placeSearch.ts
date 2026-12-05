// Venue location data comes from OpenStreetMap (ODbL: storable with attribution).
// Google Maps is used only to render the map, so no Google Places content is stored.
// Autocomplete uses Photon; the public Nominatim server forbids autocomplete and is used
// only for one-off reverse geocoding of a map click.

const PHOTON_SEARCH_URL = 'https://photon.komoot.io/api/';
const NOMINATIM_REVERSE_URL = 'https://nominatim.openstreetmap.org/reverse';
// Photon only supports default/de/en/fr; other app languages get the local (default) name.
const PHOTON_LANGUAGES = new Set(['en']);
const LARGE_TO_SMALL_ADDRESS_LANGUAGES = new Set(['ja', 'ko', 'zh']);
const RESULT_LIMIT = 6;

export interface PlaceSearchResult {
    id: string;
    name: string;
    address: string;
    lat: number;
    lng: number;
}

interface PhotonProperties {
    osm_type?: string;
    osm_id?: number;
    name?: string;
    street?: string;
    housenumber?: string;
    locality?: string;
    district?: string;
    city?: string;
    state?: string;
    country?: string;
}

interface PhotonFeature {
    geometry?: { coordinates?: [number, number] };
    properties?: PhotonProperties;
}

function formatAddress(p: PhotonProperties, lang: string): string {
    const street = [p.street, p.housenumber].filter(Boolean).join(' ');
    const smallToLarge = [street, p.locality, p.district, p.city, p.state, p.country]
        .map((part) => part?.trim())
        .filter((part): part is string => Boolean(part))
        .filter((part, i, parts) => part !== parts[i - 1]);

    return LARGE_TO_SMALL_ADDRESS_LANGUAGES.has(lang)
        ? smallToLarge.reverse().join(' ')
        : smallToLarge.join(', ');
}

async function searchPhoton(query: string, lang: string, signal?: AbortSignal): Promise<PlaceSearchResult[]> {
    const url = new URL(PHOTON_SEARCH_URL);
    url.searchParams.set('q', query);
    url.searchParams.set('limit', String(RESULT_LIMIT));
    if (PHOTON_LANGUAGES.has(lang)) {
        url.searchParams.set('lang', lang);
    }

    const res = await fetch(url.toString(), { signal });
    if (!res.ok) {
        throw new Error(`Photon search failed with status ${res.status}`);
    }
    const data: { features?: PhotonFeature[] } = await res.json();

    return (data.features ?? []).flatMap((feature) => {
        const [lng, lat] = feature.geometry?.coordinates ?? [];
        const p = feature.properties ?? {};
        if (typeof lat !== 'number' || typeof lng !== 'number' || !p.name) return [];
        return [
            {
                id: p.osm_type && p.osm_id ? `${p.osm_type}${p.osm_id}` : `${lat},${lng}`,
                name: p.name,
                address: formatAddress(p, lang),
                lat: Number(lat.toFixed(6)),
                lng: Number(lng.toFixed(6)),
            },
        ];
    });
}

export async function searchPlaces(query: string, lang: string, signal?: AbortSignal): Promise<PlaceSearchResult[]> {
    const trimmed = query.trim();
    if (!trimmed || signal?.aborted) return [];

    const results = await searchPhoton(trimmed, lang, signal);
    if (results.length > 0 || signal?.aborted) return results;

    const nfkcQuery = trimmed.normalize('NFKC').replace(/\s+/g, ' ').trim();
    return nfkcQuery && nfkcQuery !== trimmed ? searchPhoton(nfkcQuery, lang, signal) : results;
}

export async function reverseGeocode(lat: number, lng: number, lang: string): Promise<string | null> {
    try {
        const res = await fetch(`${NOMINATIM_REVERSE_URL}?format=jsonv2&lat=${lat}&lon=${lng}`, {
            headers: { 'Accept-Language': lang },
        });
        if (!res.ok) return null;
        const data = await res.json();
        return typeof data?.display_name === 'string' ? data.display_name : null;
    } catch {
        return null;
    }
}
