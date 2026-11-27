import { fireEvent, render, screen } from '@testing-library/react';
import '@testing-library/jest-dom';
import { useEventStore } from '../../store/useEventStore';
import EventMap from './EventMap';
import type { EventSummary } from '../../api/generated/model';

jest.mock('../../context/ThemeContext', () => ({
    useTheme: () => ({ theme: 'dark', toggleTheme: jest.fn() }),
}));

jest.mock('@react-google-maps/api', () => {
    const React = require('react');
    const OverlayView = ({ children }: { children?: React.ReactNode }) =>
        React.createElement('div', { 'data-testid': 'overlay-view' }, children);
    OverlayView.OVERLAY_MOUSE_TARGET = 'overlayMouseTarget';

    return {
        GoogleMap: ({ children }: { children?: React.ReactNode }) =>
            React.createElement('div', { 'data-testid': 'google-map' }, children),
        Marker: () => React.createElement('div', { 'data-testid': 'map-marker' }),
        OverlayView,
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
});
