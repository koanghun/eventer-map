import { act, fireEvent, render, screen, within } from '@testing-library/react';
import '@testing-library/jest-dom';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { I18nextProvider } from 'react-i18next';
import i18n from '../i18n/config';
import { useEventStore } from '../store/useEventStore';
import MapPage from './MapPage';

let mockSearchString = '';
let mockSetSearchParamsListener: ((next: URLSearchParams) => void) | null = null;
let mockIsAuthenticated = true;
let mockLastGetEventsParams: unknown = null;
let mockEvents: Array<{ id: string; attendeeCount?: number }> = [];
let mockHasMore = false;

jest.mock('react-router-dom', () => ({
    Link: ({ to, children, ...rest }: { to: string; children: React.ReactNode }) => {
        const React = require('react');
        return React.createElement('a', { href: to, ...rest }, children);
    },
    useSearchParams: () => {
        const React = require('react');
        const [params, setParams] = React.useState(() => new URLSearchParams(mockSearchString));
        const update = (next: URLSearchParams | string) => {
            const resolved = next instanceof URLSearchParams ? new URLSearchParams(next) : new URLSearchParams(next);
            mockSearchString = resolved.toString();
            setParams(resolved);
        };
        mockSetSearchParamsListener = update;
        return [params, update] as const;
    },
}));

jest.mock('../context/AuthContext', () => ({
    useAuth: () => ({
        isAuthenticated: mockIsAuthenticated,
        isLoading: false,
        user: mockIsAuthenticated ? { id: 'user-1', role: 'USER' } : null,
    }),
}));

jest.mock('../api/generated/events/events', () => ({
    ...jest.requireActual('../api/generated/events/events'),
    useGetEvents: (params: unknown) => {
        mockLastGetEventsParams = params;
        return {
            data: { events: mockEvents, hasMore: mockHasMore },
            isLoading: false,
            isPlaceholderData: false,
        };
    },
    useDeleteEventsEventId: () => ({ mutate: jest.fn(), isPending: false }),
}));

jest.mock('../api/generated/artists/artists', () => ({
    ...jest.requireActual('../api/generated/artists/artists'),
    useGetArtistsArtistId: () => ({ data: undefined, isLoading: false, isError: false, refetch: jest.fn() }),
}));

jest.mock('../api/generated/venues/venues', () => ({
    ...jest.requireActual('../api/generated/venues/venues'),
    useGetVenuesVenueId: () => ({ data: undefined, isLoading: false, isError: false, refetch: jest.fn() }),
}));

jest.mock('../components/common/DatePicker', () => () => <div data-testid="date-picker" />);
jest.mock('../components/events/ArtistSearch', () => () => <div data-testid="artist-search" />);
jest.mock('../components/events/PersonalFilterTabs', () => () => <div data-testid="personal-filter-tabs" />);
jest.mock('../components/events/EntityInfoCard', () => ({
    ArtistInfoCard: () => <div data-testid="artist-info" />,
    FollowingArtistsInfoCard: () => <div data-testid="following-info" />,
    VenueInfoCard: () => <div data-testid="venue-info" />,
}));
jest.mock('../components/events/EventList', () => ({ events }: { events: Array<{ id: string }> }) => (
    <div data-testid="event-list" data-ids={events.map((e) => e.id).join(',')} />
));
jest.mock('../components/map/EventMap', () => ({ events }: { events: Array<{ id: string }> }) => (
    <div data-testid="event-map" data-ids={events.map((e) => e.id).join(',')} />
));
jest.mock('../components/events/EventFormPane', () => ({
    editingEvent,
    onClose,
}: {
    editingEvent?: { id?: string } | null;
    onClose: () => void;
}) => (
    <div data-testid="event-form-pane" data-editing-id={editingEvent?.id ?? ''}>
        <button type="button" onClick={onClose}>
            close-form
        </button>
    </div>
));
jest.mock('../components/events/EventDetailPane', () => ({
    onEdit,
}: {
    onEdit?: () => void;
}) => (
    <div data-testid="event-detail-pane">
        {onEdit && (
            <button type="button" onClick={onEdit}>
                edit-event
            </button>
        )}
    </div>
));

describe('MapPage form visibility invariants', () => {
    beforeEach(async () => {
        jest.clearAllMocks();
        mockSearchString = '';
        mockSetSearchParamsListener = null;
        mockIsAuthenticated = true;
        mockEvents = [];
        mockHasMore = false;
        await i18n.changeLanguage('ko');
        useEventStore.setState({
            selectedEvent: null,
            selectionSeq: 0,
            mapBounds: null,
            viewportBounds: null,
            mapCenterTarget: null,
        });
    });

    const renderMapPage = (initialSearch = '') => {
        mockSearchString = initialSearch;
        const queryClient = new QueryClient({
            defaultOptions: { queries: { retry: false } },
        });
        const renderTree = () => (
            <QueryClientProvider client={queryClient}>
                <I18nextProvider i18n={i18n}>
                    <MapPage />
                </I18nextProvider>
            </QueryClientProvider>
        );
        const utils = render(renderTree());
        return {
            ...utils,
            rerenderPage: () => utils.rerender(renderTree()),
        };
    };

    it.each([
        ['artistId=artist-1&start=2026-11-30', { artistId: 'artist-1' }],
        ['venueId=venue-1&start=2026-11-30', { venueId: 'venue-1' }],
    ])('queries entity search (%s) from the start date without an end date', (search, expected) => {
        renderMapPage(search);

        expect(mockLastGetEventsParams).toEqual(
            expect.objectContaining({ ...expected, startDate: '2026-11-30', endDate: undefined, limit: 200 }),
        );
    });

    it('reads the category filter from the URL and toggles it via the chips', () => {
        renderMapPage('category=MUSICAL,GAME,LIVE&artistId=artist-1&start=2026-11-30');

        expect(mockLastGetEventsParams).toEqual(expect.objectContaining({ category: ['LIVE', 'MUSICAL'], artistId: 'artist-1' }));

        const group = screen.getByRole('group', { name: '카테고리' });
        expect(within(group).getByRole('button', { name: '라이브' })).toHaveAttribute('aria-pressed', 'true');

        fireEvent.click(within(group).getByRole('button', { name: '연극' }));
        expect(new URLSearchParams(mockSearchString).get('category')).toBe('LIVE,MUSICAL,PLAY');
        expect(mockLastGetEventsParams).toEqual(expect.objectContaining({ category: ['LIVE', 'MUSICAL', 'PLAY'] }));

        fireEvent.click(within(group).getByRole('button', { name: '전체' }));
        expect(new URLSearchParams(mockSearchString).has('category')).toBe(false);
        expect(mockLastGetEventsParams).toEqual(expect.objectContaining({ category: undefined }));
    });

    it('sorts the entity search sidebar list by attendees while keeping server date order for the map', () => {
        mockEvents = [
            { id: 'soon-few', attendeeCount: 1 },
            { id: 'mid-many', attendeeCount: 9 },
            { id: 'late-none' },
            { id: 'late-many', attendeeCount: 9 },
        ];
        renderMapPage('artistId=artist-1&start=2026-11-30');

        expect(screen.getByTestId('event-list')).toHaveAttribute('data-ids', 'mid-many,late-many,soon-few,late-none');
        expect(screen.getByTestId('event-map')).toHaveAttribute('data-ids', 'soon-few,mid-many,late-none,late-many');
    });

    it.each([
        ['artistId=artist-1&start=2026-11-30', true, true],
        ['venueId=venue-1&start=2026-11-30', true, true],
        ['artistId=artist-1&start=2026-11-30', false, false],
        ['', true, false],
    ])('shows the entity search has-more hint for "%s" when hasMore=%s -> %s', (search, hasMore, visible) => {
        mockHasMore = hasMore;
        renderMapPage(search);

        const hint = screen.queryByText('가까운 일정 200건까지 표시됩니다. 날짜 필터로 기간을 좁히면 이후 일정도 볼 수 있습니다.');
        expect(hint !== null).toBe(visible);
    });

    it('keeps server order for the sidebar list outside entity search', () => {
        mockEvents = [
            { id: 'a', attendeeCount: 1 },
            { id: 'b', attendeeCount: 9 },
        ];
        renderMapPage('myAction=bookmarked');

        expect(screen.getByTestId('event-list')).toHaveAttribute('data-ids', 'a,b');
    });

    it('closes an open form immediately when switching to a personal filter and allows opening a form while inside one', () => {
        renderMapPage('');

        fireEvent.click(screen.getByRole('button', { name: /새 이벤트/ }));
        expect(screen.getByTestId('event-form-pane')).toBeInTheDocument();

        // Switching to a personal filter closes the form immediately
        act(() => {
            mockSetSearchParamsListener?.(new URLSearchParams('myAction=bookmarked'));
        });
        expect(screen.queryByTestId('event-form-pane')).not.toBeInTheDocument();

        // Clicking "+ 새 이벤트" while already inside the personal filter still opens the form
        fireEvent.click(screen.getByRole('button', { name: /새 이벤트/ }));
        expect(screen.getByTestId('event-form-pane')).toBeInTheDocument();

        // Closing the form and clearing the personal filter does not reopen it
        fireEvent.click(screen.getByRole('button', { name: 'close-form' }));
        expect(screen.queryByTestId('event-form-pane')).not.toBeInTheDocument();

        act(() => {
            mockSetSearchParamsListener?.(new URLSearchParams(''));
        });
        expect(screen.queryByTestId('event-form-pane')).not.toBeInTheDocument();
    });

    it('does not resurrect a closed form when returning from myAction=bookmarked back to / without clicking close', () => {
        renderMapPage('');

        fireEvent.click(screen.getByRole('button', { name: /새 이벤트/ }));
        expect(screen.getByTestId('event-form-pane')).toBeInTheDocument();

        act(() => {
            mockSetSearchParamsListener?.(new URLSearchParams('myAction=bookmarked'));
        });
        expect(screen.queryByTestId('event-form-pane')).not.toBeInTheDocument();

        // Returning to / (e.g., browser back) must keep the form closed
        act(() => {
            mockSetSearchParamsListener?.(new URLSearchParams(''));
        });
        expect(screen.queryByTestId('event-form-pane')).not.toBeInTheDocument();
    });

    it('does not resurrect a closed form when cycling myAction=bookmarked -> attending -> bookmarked', () => {
        renderMapPage('myAction=bookmarked');

        fireEvent.click(screen.getByRole('button', { name: /새 이벤트/ }));
        expect(screen.getByTestId('event-form-pane')).toBeInTheDocument();

        act(() => {
            mockSetSearchParamsListener?.(new URLSearchParams('myAction=attending'));
        });
        expect(screen.queryByTestId('event-form-pane')).not.toBeInTheDocument();

        act(() => {
            mockSetSearchParamsListener?.(new URLSearchParams('myAction=bookmarked'));
        });
        expect(screen.queryByTestId('event-form-pane')).not.toBeInTheDocument();
    });

    it('supports selectEvent -> onEdit -> select another event -> clearSelection without freezing or reopening form', () => {
        renderMapPage('');

        act(() => {
            useEventStore.getState().selectEvent({ id: 'evt-1', title: 'Live 1' });
        });
        expect(screen.getByTestId('event-detail-pane')).toBeInTheDocument();

        fireEvent.click(screen.getByRole('button', { name: 'edit-event' }));
        expect(screen.getByTestId('event-form-pane')).toHaveAttribute('data-editing-id', 'evt-1');

        act(() => {
            useEventStore.getState().selectEvent({ id: 'evt-2', title: 'Live 2' });
        });
        expect(screen.queryByTestId('event-form-pane')).not.toBeInTheDocument();
        expect(screen.getByTestId('event-detail-pane')).toBeInTheDocument();

        act(() => {
            useEventStore.getState().clearSelection();
        });
        expect(screen.queryByTestId('event-detail-pane')).not.toBeInTheDocument();
        expect(screen.queryByTestId('event-form-pane')).not.toBeInTheDocument();
    });

    it('brings the map to the front on mobile when the map is asked to focus somewhere', () => {
        renderMapPage();
        fireEvent.click(screen.getByRole('button', { name: '목록' }));
        expect(screen.getByRole('button', { name: '지도' })).toHaveAttribute('aria-pressed', 'false');
        act(() => useEventStore.getState().focusMap({ lat: 35, lng: 139, zoom: 14 }));
        expect(screen.getByRole('button', { name: '지도' })).toHaveAttribute('aria-pressed', 'true');
    });

    it('closes an open form on logout and never resurrects a hidden form on / -> bookmarked -> logout', () => {
        const { rerenderPage } = renderMapPage('');

        // Direct logout while form is open at /
        fireEvent.click(screen.getByRole('button', { name: /새 이벤트/ }));
        expect(screen.getByTestId('event-form-pane')).toBeInTheDocument();

        mockIsAuthenticated = false;
        rerenderPage();
        expect(screen.queryByTestId('event-form-pane')).not.toBeInTheDocument();

        // Log back in: previously closed form stays closed
        mockIsAuthenticated = true;
        rerenderPage();
        expect(screen.queryByTestId('event-form-pane')).not.toBeInTheDocument();

        // Open form at / -> switch to bookmarked -> logout (resets personalFilterKey to '') -> must stay closed
        fireEvent.click(screen.getByRole('button', { name: /새 이벤트/ }));
        expect(screen.getByTestId('event-form-pane')).toBeInTheDocument();

        act(() => {
            mockSetSearchParamsListener?.(new URLSearchParams('myAction=bookmarked'));
        });
        expect(screen.queryByTestId('event-form-pane')).not.toBeInTheDocument();

        mockIsAuthenticated = false;
        rerenderPage();
        expect(screen.queryByTestId('event-form-pane')).not.toBeInTheDocument();
    });
});
