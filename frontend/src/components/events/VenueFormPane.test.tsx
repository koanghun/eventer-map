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

let mockNearbyVenues: Array<{ id: string; officialName: string; address?: string; distanceMeters: number }> = [];
const mockUseGetVenuesNearby = jest.fn();

jest.mock('../../api/generated/venues/venues', () => ({
    ...jest.requireActual('../../api/generated/venues/venues'),
    useGetVenuesSearch: () => mockExistingVenueSearchResponse,
    useGetVenuesNearby: (params: unknown, options: { query?: { enabled?: boolean } }) => {
        mockUseGetVenuesNearby(params, options);
        return { data: options?.query?.enabled ? mockNearbyVenues : undefined };
    },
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
        mockNearbyVenues = [];
        await i18n.changeLanguage('ko');
        useEventStore.setState({
            isPickingVenueLocation: false,
            venueDraftLocation: null,
        });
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

    it('searches places on OpenStreetMap (Photon) without Google Places and caches via TanStack Query', async () => {
        const fetchMock = jest.fn().mockResolvedValue({
            ok: true,
            json: async () => ({
                features: [
                    {
                        geometry: { coordinates: [139.749885, 35.693318] },
                        properties: { osm_type: 'W', osm_id: 999, name: 'Nippon Budokan', city: 'Chiyoda', state: 'Tokyo' },
                    },
                ],
            }),
        });
        global.fetch = fetchMock as unknown as typeof fetch;

        renderPane('Budokan');

        expect(await screen.findByText('Nippon Budokan')).toBeInTheDocument();
        expect(screen.getByText('Tokyo Chiyoda')).toBeInTheDocument();
        expect(screen.getByText('© OpenStreetMap contributors')).toBeInTheDocument();
        expect(fetchMock).toHaveBeenCalledTimes(1);
        expect(String(fetchMock.mock.calls[0][0])).toContain('photon.komoot.io/api/');
    });

    it('shows venues already registered near the picked location (e.g. under another-language name) and selects one', async () => {
        mockNearbyVenues = [
            { id: 'venue-budokan', officialName: '일본 무도관', address: '도쿄도 지요다구', distanceMeters: 3.2 },
        ];
        const { onCreated } = renderPane('');

        expect(screen.queryByText('일본 무도관')).not.toBeInTheDocument();

        act(() => {
            useEventStore.getState().setVenueDraftLocation({
                lat: 35.693318,
                lng: 139.749885,
                address: '東京都千代田区北の丸公園2-3',
            });
        });

        expect(await screen.findByText('일본 무도관')).toBeInTheDocument();
        expect(mockUseGetVenuesNearby).toHaveBeenLastCalledWith(
            { latitude: 35.693318, longitude: 139.749885 },
            expect.objectContaining({ query: expect.objectContaining({ enabled: true }) })
        );

        fireEvent.click(screen.getByRole('button', { name: /일본 무도관/ }));
        expect(onCreated).toHaveBeenCalledWith(expect.objectContaining({ id: 'venue-budokan' }));
    });

    it('guides the user to drop a pin on the map when the search does not find the place', async () => {
        global.fetch = jest.fn().mockResolvedValue({
            ok: true,
            json: async () => ({
                features: [
                    {
                        geometry: { coordinates: [139.7, 35.6] },
                        properties: { osm_type: 'N', osm_id: 5, name: 'Some Other Hall', city: 'Shibuya' },
                    },
                ],
            }),
        }) as unknown as typeof fetch;

        renderPane('New Livehouse');

        // Results exist but may not include the wanted (new) place: hint inside the dropdown
        expect(await screen.findByText('Some Other Hall')).toBeInTheDocument();
        expect(screen.getAllByText(/지도에서 위치를 클릭해 핀을 찍으면/)).toHaveLength(1);

        // Clicking outside (e.g. toward the map) closes the dropdown; the hint stays under the input
        fireEvent.mouseDown(document.body);
        await waitFor(() => expect(screen.queryByText('Some Other Hall')).not.toBeInTheDocument());
        expect(screen.getByText(/지도에서 위치를 클릭해 핀을 찍으면/)).toBeInTheDocument();
        expect(screen.getByText(/하단 '지도' 탭/)).toBeInTheDocument();

        // Once a pin is dropped the hint is no longer needed
        act(() => {
            useEventStore.getState().setVenueDraftLocation({ lat: 35.661, lng: 139.698, address: 'Shibuya' });
        });
        expect(screen.queryByText(/지도에서 위치를 클릭해 핀을 찍으면/)).not.toBeInTheDocument();
    });

    it('flushes debounce on Enter without firing duplicate competing requests', async () => {
        jest.useFakeTimers();

        const fetchMock = jest.fn().mockResolvedValue({
            ok: true,
            json: async () => ({
                features: [
                    {
                        geometry: { coordinates: [139.751891, 35.70564] },
                        properties: { osm_type: 'W', osm_id: 101, name: 'Tokyo Dome', city: 'Bunkyo' },
                    },
                ],
            }),
        });
        global.fetch = fetchMock as unknown as typeof fetch;

        renderPane('');

        const searchInput = screen.getByLabelText(/장소 검색/);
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
            });
        });

        expect(latInput.value).toBe('35.693318');
        expect(lngInput.value).toBe('139.749885');
        expect(addressInput.value).toBe('Chiyoda, Tokyo');
    });

    it('replaces the searched place address when switching to a map pin, including an address-less pin', async () => {
        mockCreateVenue.mockResolvedValue({
            id: 'venue-new',
            officialName: 'Shibuya Hall',
            latitude: 35.693318,
            longitude: 139.749885,
        });

        global.fetch = jest.fn().mockResolvedValue({
            ok: true,
            json: async () => ({
                features: [
                    {
                        geometry: { coordinates: [139.701636, 35.658034] },
                        properties: { osm_type: 'N', osm_id: 1, name: 'Shibuya Hall', city: 'Shibuya', state: 'Tokyo' },
                    },
                ],
            }),
        }) as unknown as typeof fetch;

        renderPane('Shibuya Hall');

        // 1. Select searched place A
        fireEvent.click(await screen.findByText('Shibuya Hall'));
        const addressInput = screen.getByLabelText('주소') as HTMLInputElement;
        expect(addressInput.value).toBe('Tokyo Shibuya');

        // 2. Click map pin B (new reverse-geocoded address)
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
            }),
        });

        // 3. Click map pin C where reverse geocoding fails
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
            }),
        });
    });

    it('overrides ScrollArea Viewport display:table and applies min-w-0 across venue inputs on long strings', () => {
        const longUnbrokenName = 'SuperLongUnbrokenVenueOfficialName'.repeat(4);
        renderPane(longUnbrokenName);

        expect(screen.getByTestId('scroll-area-viewport')).toHaveClass('[&>div]:!block');
        expect(screen.getByRole('heading', { level: 2 })).toHaveClass('min-w-0');

        expect(screen.getByLabelText(/장소 검색/)).toHaveClass('min-w-0');
        expect(screen.getByLabelText(/공식 이름/)).toHaveClass('min-w-0');
        expect(screen.getByLabelText('주소')).toHaveClass('min-w-0');
        expect(screen.getByPlaceholderText(/위도/)).toHaveClass('min-w-0');
        expect(screen.getByPlaceholderText(/경도/)).toHaveClass('min-w-0');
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

    it('sends the trimmed English name so the venue is searchable in English', async () => {
        mockCreateVenue.mockResolvedValue({ id: 'v-dome', officialName: '東京ドーム' });
        renderPane('');
        fireEvent.change(screen.getByLabelText(/공식 이름/), { target: { value: '東京ドーム' } });
        fireEvent.change(screen.getByLabelText(/영문 이름/), { target: { value: '  Tokyo Dome ' } });
        fireEvent.change(screen.getByPlaceholderText(/위도/), { target: { value: '35.7056' } });
        fireEvent.change(screen.getByPlaceholderText(/경도/), { target: { value: '139.7519' } });
        fireEvent.click(screen.getByRole('button', { name: '등록하기' }));

        await waitFor(() =>
            expect(mockCreateVenue).toHaveBeenCalledWith({
                data: expect.objectContaining({ officialName: '東京ドーム', englishName: 'Tokyo Dome' }),
            })
        );
    });
});
