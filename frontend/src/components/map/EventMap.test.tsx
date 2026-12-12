import { act, fireEvent, render, screen } from '@testing-library/react';
import '@testing-library/jest-dom';
import { useEventStore } from '../../store/useEventStore';
import EventMap from './EventMap';
import '../../i18n/config';
import type { EventSummary, MascotLocation } from '../../api/generated/model';

let mockMascotLocation: MascotLocation | undefined;
jest.mock('../../hooks/useMascotLocation', () => ({ useMascotLocation: () => mockMascotLocation }));

jest.mock('../../context/ThemeContext', () => ({
    useTheme: () => ({ theme: 'dark', toggleTheme: jest.fn() }),
}));

let mockMapClickHandler: ((e: unknown) => void) | undefined;
const mockReverseGeocode = jest.fn();

jest.mock('../../lib/placeSearch', () => ({
    reverseGeocode: (...args: unknown[]) => mockReverseGeocode(...args),
}));

jest.mock('@react-google-maps/api', () => {
    const React = require('react');
    const OverlayViewF = ({ children }: { children?: React.ReactNode }) =>
        React.createElement('div', { 'data-testid': 'overlay-view' }, children);

    return {
        GoogleMap: ({ children, onClick }: { children?: React.ReactNode; onClick?: (e: unknown) => void }) => {
            mockMapClickHandler = onClick;
            return React.createElement('div', { 'data-testid': 'google-map' }, children);
        },
        Marker: () => React.createElement('div', { 'data-testid': 'map-marker' }),
        OverlayViewF,
    };
});

jest.mock('./GroupEventInfoWindow', () => ({
    __esModule: true,
    default: ({ events }: { events: EventSummary[] }) => {
        const React = require('react');
        return React.createElement(
            'div',
            { 'data-testid': 'group-info-window' },
            events.map((e) => e.title).join(', ')
        );
    },
}));

jest.mock('./SingleEventInfoWindow', () => ({
    __esModule: true,
    default: ({ event }: { event: EventSummary }) => {
        const React = require('react');
        return React.createElement('div', { 'data-testid': 'single-info-window' }, event.title);
    },
}));

describe('EventMap GroupEventInfoWindow and avatar marker state resets', () => {
    beforeEach(() => {
        jest.clearAllMocks();
        useEventStore.setState({
            selectedEvent: null,
            selectionSeq: 0,
            mapBounds: null,
            viewportBounds: null,
            mapCenterTarget: null,
            isPickingVenueLocation: false,
            venueDraftLocation: null,
        });
    });

    const groupedEvents: EventSummary[] = [
        {
            id: 'evt-1',
            title: 'Morning Live',
            venueName: 'Tokyo Dome',
            latitude: 35.7056,
            longitude: 139.7519,
            attendeeCount: 10,
            topArtistName: 'YOASOBI',
            topArtistProfileImageUrl: 'https://example.com/a.jpg',
        },
        {
            id: 'evt-2',
            title: 'Evening Live',
            venueName: 'Tokyo Dome',
            latitude: 35.7056,
            longitude: 139.7519,
            attendeeCount: 5,
            topArtistName: 'Perfume',
        },
    ];

    it('permanently clears GroupEventInfoWindow when activeFilterKey cycles undefined -> bookmarked -> undefined', () => {
        const { rerender } = render(
            <EventMap events={groupedEvents} activeFilterKey={undefined} />
        );

        fireEvent.click(screen.getByTitle('Morning Live (YOASOBI)'));
        expect(screen.getByTestId('group-info-window')).toHaveTextContent('Morning Live, Evening Live');

        rerender(<EventMap events={groupedEvents} activeFilterKey="bookmarked" />);
        expect(screen.queryByTestId('group-info-window')).not.toBeInTheDocument();

        // Returning to undefined must NOT resurrect the closed GroupEventInfoWindow
        rerender(<EventMap events={groupedEvents} activeFilterKey={undefined} />);
        expect(screen.queryByTestId('group-info-window')).not.toBeInTheDocument();
    });

    it('resets EventAvatarMarker image error when profileUrl cycles A -> B -> A', () => {
        const eventWithUrl = (url: string): EventSummary[] => [
            {
                id: 'evt-1',
                title: 'Solo Live',
                latitude: 35.7056,
                longitude: 139.7519,
                topArtistName: 'YOASOBI',
                topArtistProfileImageUrl: url,
            },
        ];

        const { rerender } = render(
            <EventMap events={eventWithUrl('https://example.com/a.jpg')} />
        );

        fireEvent.error(screen.getByRole('img', { name: 'YOASOBI' }));
        expect(screen.queryByRole('img', { name: 'YOASOBI' })).not.toBeInTheDocument();

        rerender(<EventMap events={eventWithUrl('https://example.com/b.jpg')} />);
        expect(screen.getByRole('img', { name: 'YOASOBI' })).toHaveAttribute(
            'src',
            'https://example.com/b.jpg'
        );

        rerender(<EventMap events={eventWithUrl('https://example.com/a.jpg')} />);
        expect(screen.getByRole('img', { name: 'YOASOBI' })).toHaveAttribute(
            'src',
            'https://example.com/a.jpg'
        );
    });

    describe('ultra orange priority', () => {
        const at = (lat: number, lng: number) => ({ latitude: lat, longitude: lng });

        it('shows the ultra orange event as the representative over a more popular one at the same venue', () => {
            render(
                <EventMap
                    events={[
                        { id: 'popular', title: 'Popular Live', attendeeCount: 300, ...at(35.7056, 139.7519) },
                        { id: 'boosted', title: 'Boosted Live', attendeeCount: 1, ultraOrangeCount: 2, ...at(35.7056, 139.7519) },
                    ]}
                />
            );
            expect(screen.getByTitle('Boosted Live')).toBeInTheDocument();
            expect(screen.queryByTitle('Popular Live')).not.toBeInTheDocument();
        });

        it('prefers the event with more ultra oranges when two boosted events overlap', () => {
            render(
                <EventMap
                    events={[
                        { id: 'few', title: 'Few Oranges', ultraOrangeCount: 3, attendeeCount: 50, ...at(35.7056, 139.7519) },
                        { id: 'many', title: 'Many Oranges', ultraOrangeCount: 12, ...at(35.7056, 139.7519) },
                    ]}
                />
            );
            const marker = screen.getByTitle('Many Oranges');
            expect(marker).toHaveTextContent('12');
            expect(marker).toHaveTextContent('+1');
        });

        it('raises boosted markers above others and stacks more oranges higher', () => {
            render(
                <EventMap
                    events={[
                        { id: 'plain', title: 'Plain', attendeeCount: 99, ...at(35.0, 135.0) },
                        { id: 'small', title: 'Small', ultraOrangeCount: 1, ...at(34.0, 133.0) },
                        { id: 'big', title: 'Big', ultraOrangeCount: 30, ...at(33.0, 131.0) },
                    ]}
                />
            );
            const z = (title: string) => Number(screen.getByTitle(title).style.zIndex || 0);
            expect(z('Small')).toBeGreaterThan(z('Plain'));
            expect(z('Big')).toBeGreaterThan(z('Small'));
        });

        it('replaces a cluster with the glowing representative when it contains an ultra orange event', () => {
            const nearby = [
                { id: 'a', title: 'Hall A', attendeeCount: 80, ...at(35.70560, 139.75190) },
                { id: 'b', title: 'Hall B', attendeeCount: 2, ...at(35.70562, 139.75192) },
            ];
            const { rerender } = render(<EventMap events={nearby} />);
            // 부스트가 없으면 일반 클러스터(개수 표시)
            expect(screen.getByText('2')).toBeInTheDocument();
            expect(screen.queryByTitle('Hall A')).not.toBeInTheDocument();

            rerender(<EventMap events={[nearby[0], { ...nearby[1], ultraOrangeCount: 1 }]} />);
            const marker = screen.getByTitle('Hall B');
            expect(marker).toHaveTextContent('+1');
        });
    });
});

describe('EventMap venue location picking', () => {
    const deferred = () => {
        let resolve!: (value: string | null) => void;
        const promise = new Promise<string | null>((r) => {
            resolve = r;
        });
        return { promise, resolve };
    };
    const clickMap = (lat: number, lng: number) =>
        act(() => {
            mockMapClickHandler?.({ latLng: { lat: () => lat, lng: () => lng } });
        });

    beforeEach(() => {
        mockReverseGeocode.mockReset();
        useEventStore.setState({ isPickingVenueLocation: true, venueDraftLocation: null });
    });

    it('pins immediately and ignores a stale reverse-geocode response from an earlier click', async () => {
        const first = deferred();
        const second = deferred();
        mockReverseGeocode.mockReturnValueOnce(first.promise).mockReturnValueOnce(second.promise);
        render(<EventMap events={[]} />);

        clickMap(35.1, 139.1);
        expect(useEventStore.getState().venueDraftLocation).toEqual({ lat: 35.1, lng: 139.1 });

        clickMap(35.2, 139.2);
        await act(async () => {
            second.resolve('Address B');
            await second.promise;
        });
        await act(async () => {
            first.resolve('Address A');
            await first.promise;
        });

        expect(useEventStore.getState().venueDraftLocation).toEqual({ lat: 35.2, lng: 139.2, address: 'Address B' });
    });

    it('does not resurrect the draft when the venue form closes before the response arrives', async () => {
        const pending = deferred();
        mockReverseGeocode.mockReturnValueOnce(pending.promise);
        render(<EventMap events={[]} />);

        clickMap(35.1, 139.1);
        act(() => {
            useEventStore.setState({ isPickingVenueLocation: false, venueDraftLocation: null });
        });
        await act(async () => {
            pending.resolve('Address A');
            await pending.promise;
        });

        expect(useEventStore.getState().venueDraftLocation).toBeNull();
    });
});

describe('EventMap mascot', () => {
    const mascot: MascotLocation = {
        from: { latitude: 35.6, longitude: 139.7 },
        to: { latitude: 34.7, longitude: 135.5 },
        departedAt: '2026-12-12T00:00:00Z',
        arrivesAt: '2026-12-12T05:00:00Z',
        displayName: 'Mascot',
        event: { id: 'far', title: 'Far Live' },
    };

    beforeEach(() => {
        useEventStore.setState({ selectedEvent: null, isPickingVenueLocation: false });
        mockMascotLocation = mascot;
    });
    afterEach(() => {
        mockMascotLocation = undefined;
    });

    it('opens the info window at the venue of an event missing from the list', () => {
        render(<EventMap events={[]} />);
        fireEvent.click(screen.getByRole('button', { name: /Far Live/ }));
        expect(screen.getByTestId('single-info-window')).toHaveTextContent('Far Live');
        expect(useEventStore.getState().selectedEvent).toMatchObject({ id: 'far', latitude: 34.7, longitude: 135.5 });
    });

    it('selects the full event when it is in the list', () => {
        const listed: EventSummary = { id: 'far', title: 'Far Live', attendeeCount: 7, latitude: 34.7, longitude: 135.5 };
        render(<EventMap events={[listed]} />);
        fireEvent.click(screen.getByRole('button', { name: /Mascot/ }));
        expect(useEventStore.getState().selectedEvent).toBe(listed);
    });
});
