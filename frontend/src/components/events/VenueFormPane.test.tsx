import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import '@testing-library/jest-dom';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { I18nextProvider } from 'react-i18next';
import i18n from '../../i18n/config';
import { useEventStore } from '../../store/useEventStore';
import VenueFormPane from './VenueFormPane';

const mockCreateVenue = jest.fn();
let mockExistingVenueSearchResponse: {
    data: Array<{ id?: string; officialName?: string; address?: string; status?: 'PENDING' | 'APPROVED' | 'REJECTED' }>;
    isFetching: boolean;
    isError: boolean;
} = {
    data: [],
    isFetching: false,
    isError: false,
};

jest.mock('../../api/generated/venues/venues', () => ({
    ...jest.requireActual('../../api/generated/venues/venues'),
    useGetVenuesSearch: () => mockExistingVenueSearchResponse,
    usePostVenues: () => ({
        mutateAsync: mockCreateVenue,
        isPending: false,
    }),
}));

describe('VenueFormPane', () => {
    const originalFetch = global.fetch;

    beforeAll(() => {
        if (typeof globalThis.ResizeObserver === 'undefined') {
            globalThis.ResizeObserver = class {
                observe() {}
                unobserve() {}
                disconnect() {}
            } as unknown as typeof ResizeObserver;
        }
    });

    beforeEach(async () => {
        jest.clearAllMocks();
        mockExistingVenueSearchResponse = { data: [], isFetching: false, isError: false };
        await i18n.changeLanguage('ko');
        useEventStore.setState({
            isPickingVenueLocation: false,
            venueDraftLocation: null,
        });
        delete (window as any).google;
    });

    afterEach(() => {
        global.fetch = originalFetch;
        jest.useRealTimers();
    });

    const renderPane = (initialName = '', onCreated = jest.fn()) => {
        const queryClient = new QueryClient({
            defaultOptions: { queries: { retry: false } },
        });
        return {
            onCreated,
            ...render(
                <QueryClientProvider client={queryClient}>
                    <I18nextProvider i18n={i18n}>
                        <VenueFormPane
                            initialName={initialName}
                            onBack={jest.fn()}
                            onCreated={onCreated}
                        />
                    </I18nextProvider>
                </QueryClientProvider>
            ),
        };
    };

    it('falls back to OpenStreetMap Nominatim when Google Places fails and caches via TanStack Query', async () => {
        (window as any).google = {
            maps: {
                places: {
                    PlacesServiceStatus: { OK: 'OK', ZERO_RESULTS: 'ZERO_RESULTS' },
                    PlacesService: class {
                        textSearch(_req: any, cb: (results: any, status: string) => void) {
                            cb(null, 'ZERO_RESULTS');
                        }
                    },
                },
                Geocoder: class {
                    geocode(_req: any, cb: (results: any, status: string) => void) {
                        cb(null, 'ZERO_RESULTS');
                    }
                },
            },
        };

        const fetchMock = jest.fn().mockResolvedValue({
            ok: true,
            json: async () => [
                {
                    place_id: 999,
                    name: 'Nippon Budokan',
                    display_name: 'Nippon Budokan, Chiyoda, Tokyo',
                    lat: '35.693318',
                    lon: '139.749885',
                },
            ],
        });
        global.fetch = fetchMock as unknown as typeof fetch;

        renderPane('Budokan');

        expect(await screen.findByText('Nippon Budokan')).toBeInTheDocument();
        expect(screen.getByText('Nippon Budokan, Chiyoda, Tokyo')).toBeInTheDocument();
        expect(fetchMock).toHaveBeenCalledTimes(1);
        expect(String(fetchMock.mock.calls[0][0])).toContain('nominatim.openstreetmap.org/search');
    });

    it('flushes debounce on Enter without firing duplicate competing requests', async () => {
        jest.useFakeTimers();

        const fetchMock = jest.fn().mockResolvedValue({
            ok: true,
            json: async () => [
                {
                    place_id: 101,
                    name: 'Tokyo Dome',
                    display_name: 'Tokyo Dome, Bunkyo, Tokyo',
                    lat: '35.70564',
                    lon: '139.751891',
                },
            ],
        });
        global.fetch = fetchMock as unknown as typeof fetch;

        renderPane('');

        const searchInput = screen.getByLabelText(/Google 지도 장소 검색/);
        fireEvent.change(searchInput, { target: { value: 'Tokyo Dome' } });
        fireEvent.keyDown(searchInput, { key: 'Enter' });

        await waitFor(() => {
            expect(fetchMock).toHaveBeenCalledTimes(1);
        });
        expect(await screen.findByText('Tokyo Dome')).toBeInTheDocument();

        // Advancing past debounce window and pressing Enter again must not trigger a duplicate fetch
        act(() => {
            jest.advanceTimersByTime(500);
        });
        fireEvent.keyDown(searchInput, { key: 'Enter' });

        await waitFor(() => {
            expect(fetchMock).toHaveBeenCalledTimes(1);
        });
    });

    it('syncs Zustand venueDraftLocation updates into form inputs without clobbering subsequent manual edits', () => {
        renderPane('');

        act(() => {
            useEventStore.getState().setVenueDraftLocation({
                lat: 35.658034,
                lng: 139.701636,
                address: 'Shibuya, Tokyo',
                googleMapId: 'ChIJ_shibuya',
            });
        });

        const latInput = screen.getByPlaceholderText(/위도/) as HTMLInputElement;
        const lngInput = screen.getByPlaceholderText(/경도/) as HTMLInputElement;
        const addressInput = screen.getByLabelText('주소') as HTMLInputElement;

        expect(latInput.value).toBe('35.658034');
        expect(lngInput.value).toBe('139.701636');
        expect(addressInput.value).toBe('Shibuya, Tokyo');

        // User manual edit stays intact across unrelated re-renders
        fireEvent.change(addressInput, { target: { value: 'Shibuya Custom Bldg' } });
        expect(addressInput.value).toBe('Shibuya Custom Bldg');

        // Subsequent map pin click (including clearing & re-setting Zustand draft) updates fields cleanly
        act(() => {
            useEventStore.getState().setVenueDraftLocation(null);
        });
        act(() => {
            useEventStore.getState().setVenueDraftLocation({
                lat: 35.693318,
                lng: 139.749885,
                address: 'Chiyoda, Tokyo',
                googleMapId: 'ChIJ_budokan',
            });
        });

        expect(latInput.value).toBe('35.693318');
        expect(lngInput.value).toBe('139.749885');
        expect(addressInput.value).toBe('Chiyoda, Tokyo');
    });

    it('clears stale googleMapId and address when switching from a Google place to a Nominatim or address-less map pin', async () => {
        mockCreateVenue.mockResolvedValue({
            id: 'venue-new',
            officialName: 'Shibuya Hall',
            latitude: 35.693318,
            longitude: 139.749885,
        });

        (window as any).google = {
            maps: {
                places: {
                    PlacesServiceStatus: { OK: 'OK' },
                    PlacesService: class {
                        textSearch(_req: any, cb: (results: any, status: string) => void) {
                            cb(
                                [
                                    {
                                        place_id: 'ChIJ_A',
                                        name: 'Shibuya Hall',
                                        formatted_address: 'Shibuya, Tokyo',
                                        geometry: {
                                            location: { lat: () => 35.658034, lng: () => 139.701636 },
                                        },
                                    },
                                ],
                                'OK'
                            );
                        }
                    },
                },
            },
        };

        renderPane('Shibuya Hall');

        // 1. Select Google place A (sets googleMapId='ChIJ_A', address='Shibuya, Tokyo')
        fireEvent.click(await screen.findByText('Shibuya Hall'));
        const addressInput = screen.getByLabelText('주소') as HTMLInputElement;
        expect(addressInput.value).toBe('Shibuya, Tokyo');

        // 2. Click Nominatim map pin B (googleMapId: undefined, new address)
        act(() => {
            useEventStore.getState().setVenueDraftLocation({
                lat: 35.693318,
                lng: 139.749885,
                address: 'Chiyoda, Tokyo',
            });
        });
        expect(addressInput.value).toBe('Chiyoda, Tokyo');

        fireEvent.click(screen.getByRole('button', { name: '등록하기' }));
        await waitFor(() => {
            expect(mockCreateVenue).toHaveBeenCalledTimes(1);
        });
        expect(mockCreateVenue).toHaveBeenLastCalledWith({
            data: expect.objectContaining({
                officialName: 'Shibuya Hall',
                latitude: 35.693318,
                longitude: 139.749885,
                address: 'Chiyoda, Tokyo',
                googleMapId: undefined,
            }),
        });

        // 3. Click map pin C where reverse geocoding fails (address: undefined, googleMapId: undefined)
        act(() => {
            useEventStore.getState().setVenueDraftLocation({
                lat: 35.681236,
                lng: 139.767125,
            });
        });
        expect(addressInput.value).toBe('');

        fireEvent.click(screen.getByRole('button', { name: '등록하기' }));
        await waitFor(() => {
            expect(mockCreateVenue).toHaveBeenCalledTimes(2);
        });
        expect(mockCreateVenue).toHaveBeenLastCalledWith({
            data: expect.objectContaining({
                latitude: 35.681236,
                longitude: 139.767125,
                address: undefined,
                googleMapId: undefined,
            }),
        });
    });

    it('overrides ScrollArea Viewport display:table and applies min-w-0 across venue inputs on long strings', () => {
        const longUnbrokenName = 'SuperLongUnbrokenVenueOfficialName'.repeat(4);
        renderPane(longUnbrokenName);

        expect(screen.getByTestId('scroll-area-viewport')).toHaveClass('[&>div]:!block');
        expect(screen.getByRole('heading', { level: 2 })).toHaveClass('min-w-0');

        expect(screen.getByLabelText(/Google 지도 장소 검색/)).toHaveClass('min-w-0');
        expect(screen.getByLabelText(/공식 이름/)).toHaveClass('min-w-0');
        expect(screen.getByLabelText('주소')).toHaveClass('min-w-0');
        expect(screen.getByPlaceholderText(/위도/)).toHaveClass('min-w-0');
        expect(screen.getByPlaceholderText(/경도/)).toHaveClass('min-w-0');
    });

    it('falls back to NFKC query in searchPlaces when full-width query returns no results', async () => {
        const fetchMock = jest
            .fn()
            .mockResolvedValueOnce({ ok: true, json: async () => [] })
            .mockResolvedValueOnce({
                ok: true,
                json: async () => [
                    {
                        place_id: 777,
                        name: 'Kアリーナ横浜',
                        display_name: 'K-Arena Yokohama, Nishi, Yokohama',
                        lat: '35.46421',
                        lon: '139.63112',
                    },
                ],
            });
        global.fetch = fetchMock as unknown as typeof fetch;

        renderPane('Ｋアリーナ横浜');

        expect(await screen.findByText('Kアリーナ横浜')).toBeInTheDocument();
        expect(fetchMock).toHaveBeenCalledTimes(2);
        expect(decodeURIComponent(String(fetchMock.mock.calls[1][0]))).toContain('Kアリーナ横浜');
    });

    it('surfaces proactive duplicate match and 409 VENUE_ALREADY_EXISTS so user can select existing venue', async () => {
        const existingVenue = {
            id: 'v-karena',
            officialName: 'Ｋアリーナ横浜',
            address: 'Yokohama',
            status: 'APPROVED' as const,
        };

        // 1. Proactive lookup match
        mockExistingVenueSearchResponse = {
            data: [existingVenue],
            isFetching: false,
            isError: false,
        };
        const { onCreated, unmount } = renderPane('Kアリーナ横浜');
        expect(screen.getByText('Ｋアリーナ横浜')).toBeInTheDocument();
        fireEvent.click(screen.getByRole('button', { name: '기존 회장 선택' }));
        expect(onCreated).toHaveBeenCalledWith(existingVenue);
        unmount();

        // 2. Backend 409 VENUE_ALREADY_EXISTS conflict recovery
        mockExistingVenueSearchResponse = { data: [], isFetching: false, isError: false };
        mockCreateVenue.mockRejectedValueOnce({
            response: {
                status: 409,
                data: {
                    code: 'VENUE_ALREADY_EXISTS',
                    error: 'Venue already exists',
                    existingVenue,
                },
            },
        });

        const { onCreated: onConflictCreated } = renderPane('');
        fireEvent.change(screen.getByLabelText(/공식 이름/), { target: { value: 'K-Arena' } });
        fireEvent.change(screen.getByPlaceholderText(/위도/), { target: { value: '35.464' } });
        fireEvent.change(screen.getByPlaceholderText(/경도/), { target: { value: '139.631' } });
        fireEvent.click(screen.getByRole('button', { name: '등록하기' }));

        expect(await screen.findByText('Ｋアリーナ横浜')).toBeInTheDocument();
        fireEvent.click(screen.getByRole('button', { name: '기존 회장 선택' }));
        expect(onConflictCreated).toHaveBeenCalledWith(existingVenue);
    });
});
