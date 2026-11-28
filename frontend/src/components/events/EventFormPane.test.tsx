import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import '@testing-library/jest-dom';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { I18nextProvider } from 'react-i18next';
import i18n from '../../i18n/config';
import EventFormPane from './EventFormPane';
import type { Event, EventSummary } from '../../api/generated/model';

const EVENT_FORM_DRAFT_KEY = 'eventer_map_event_form_draft';

jest.mock('../ui/calendar', () => ({
    Calendar: () => <div data-testid="mock-calendar" />,
}));

jest.mock('../../context/AuthContext', () => ({
    useAuth: () => ({
        isAuthenticated: true,
        user: { id: 'admin-1', role: 'ADMIN' },
    }),
}));

let mockEventDetailResponse: { data: Event | undefined; isFetching: boolean } = {
    data: undefined,
    isFetching: false,
};

jest.mock('../../api/generated/events/events', () => ({
    ...jest.requireActual('../../api/generated/events/events'),
    useGetEventsEventId: () => mockEventDetailResponse,
    usePostEvents: () => ({ mutateAsync: jest.fn(), isPending: false }),
    usePutEventsEventId: () => ({ mutateAsync: jest.fn(), isPending: false }),
}));

jest.mock('../../api/generated/modification-requests/modification-requests', () => ({
    ...jest.requireActual('../../api/generated/modification-requests/modification-requests'),
    useCreateModificationRequest: () => ({ mutateAsync: jest.fn(), isPending: false }),
}));

jest.mock('../../api/generated/venues/venues', () => ({
    ...jest.requireActual('../../api/generated/venues/venues'),
    useGetVenuesSearch: () => ({
        data: [],
        isFetching: false,
        isError: false,
        refetch: jest.fn(),
    }),
}));

jest.mock('../../api/generated/artists/artists', () => ({
    ...jest.requireActual('../../api/generated/artists/artists'),
    useGetArtists: () => ({
        data: [],
        isFetching: false,
        isError: false,
        refetch: jest.fn(),
    }),
}));

describe('EventFormPane', () => {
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
        sessionStorage.clear();
        mockEventDetailResponse = { data: undefined, isFetching: false };
        await i18n.changeLanguage('ko');
    });

    const renderPane = (props: Partial<React.ComponentProps<typeof EventFormPane>> = {}) => {
        const queryClient = new QueryClient({
            defaultOptions: { queries: { retry: false } },
        });
        const onClose = jest.fn();
        const utils = render(
            <QueryClientProvider client={queryClient}>
                <I18nextProvider i18n={i18n}>
                    <EventFormPane onClose={onClose} {...props} />
                </I18nextProvider>
            </QueryClientProvider>
        );
        return { queryClient, onClose, ...utils };
    };

    it('hydrates edit mode fields when eventDetail resolves and preserves user edits on background refetch', () => {
        const editingEvent: EventSummary = {
            id: 'evt-1',
            title: 'Summary Title',
            venueId: 'v-1',
            venueName: 'Summary Venue',
            status: 'APPROVED',
        };

        mockEventDetailResponse = { data: undefined, isFetching: true };
        const { rerender, queryClient, onClose } = renderPane({
            editingEvent,
            initialDate: '2026-11-27',
        });

        expect(screen.getByDisplayValue('Summary Title')).toBeInTheDocument();
        expect(screen.getByDisplayValue('Summary Venue')).toBeInTheDocument();

        // Detail query resolves
        mockEventDetailResponse = {
            data: {
                id: 'evt-1',
                title: 'Full Event Title',
                date: '2026-12-01',
                openingTime: '2026-12-01T08:00:00Z',
                startTime: '2026-12-01T09:00:00Z',
                endTime: '2026-12-01T11:30:00Z',
                venue: { id: 'v-2', officialName: 'Tokyo Dome' },
                artists: [{ id: 'a-1', officialName: 'YOASOBI' }],
                relatedLinks: ['https://example.com/live'],
                status: 'APPROVED',
            },
            isFetching: false,
        };

        rerender(
            <QueryClientProvider client={queryClient}>
                <I18nextProvider i18n={i18n}>
                    <EventFormPane
                        editingEvent={editingEvent}
                        initialDate="2026-11-27"
                        onClose={onClose}
                    />
                </I18nextProvider>
            </QueryClientProvider>
        );

        const titleInput = screen.getByDisplayValue('Full Event Title');
        expect(titleInput).toBeInTheDocument();
        expect(screen.getByDisplayValue('Tokyo Dome')).toBeInTheDocument();
        expect(screen.getByText('YOASOBI')).toBeInTheDocument();
        expect(screen.getByDisplayValue('https://example.com/live')).toBeInTheDocument();

        // User edits title; subsequent background refetch must not wipe the edit
        fireEvent.change(titleInput, { target: { value: 'User Edited Title' } });
        mockEventDetailResponse = {
            data: {
                ...mockEventDetailResponse.data!,
                title: 'Refetched Server Title',
            },
            isFetching: false,
        };

        rerender(
            <QueryClientProvider client={queryClient}>
                <I18nextProvider i18n={i18n}>
                    <EventFormPane
                        editingEvent={editingEvent}
                        initialDate="2026-11-27"
                        onClose={onClose}
                    />
                </I18nextProvider>
            </QueryClientProvider>
        );

        expect(screen.getByDisplayValue('User Edited Title')).toBeInTheDocument();
    });

    it('loads saved sessionStorage draft in create mode and persists edits back to sessionStorage', async () => {
        sessionStorage.setItem(
            EVENT_FORM_DRAFT_KEY,
            JSON.stringify({
                title: 'Saved Draft Concert',
                date: '2026-12-20',
                doorsOpen: '17:00',
                startTime: '18:00',
                endTime: '20:30',
                venueId: 'v-1',
                venueQuery: 'Budokan',
                selectedVenue: { id: 'v-1', officialName: 'Budokan' },
                selectedArtists: [{ id: 'a-1', officialName: 'Perfume' }],
                links: ['https://example.com/ticket'],
            })
        );

        renderPane({ editingEvent: null, initialDate: '2026-11-27' });

        const titleInput = screen.getByDisplayValue('Saved Draft Concert');
        expect(titleInput).toBeInTheDocument();
        expect(screen.getByDisplayValue('Budokan')).toBeInTheDocument();
        expect(screen.getByText('Perfume')).toBeInTheDocument();

        fireEvent.change(titleInput, { target: { value: 'Updated Draft Concert' } });

        await waitFor(() => {
            const stored = JSON.parse(sessionStorage.getItem(EVENT_FORM_DRAFT_KEY) || '{}');
            expect(stored.title).toBe('Updated Draft Concert');
        });
    });

    it('overrides ScrollArea Viewport display:table and constrains long artist chips and grid time inputs', () => {
        const longArtistName = 'VeryLongUnbrokenArtistGroupName1234567890ABCDEFGHIJKLMNOPQRSTUVWXYZ';
        sessionStorage.setItem(
            EVENT_FORM_DRAFT_KEY,
            JSON.stringify({
                title: 'LongUnbrokenTitle'.repeat(6),
                date: '2026-12-20',
                doorsOpen: '17:00',
                startTime: '18:00',
                endTime: '20:30',
                venueId: 'v-1',
                venueQuery: 'Budokan',
                selectedVenue: { id: 'v-1', officialName: 'Budokan' },
                selectedArtists: [{ id: 'a-long', officialName: longArtistName }],
                links: ['https://example.com/' + 'x'.repeat(80)],
            })
        );

        renderPane({ editingEvent: null, initialDate: '2026-11-27' });

        expect(screen.getByTestId('scroll-area-viewport')).toHaveClass('[&>div]:!block');
        expect(screen.getByRole('heading', { level: 2 })).toHaveClass('min-w-0');

        const artistLabel = screen.getByText(longArtistName);
        expect(artistLabel).toHaveClass('truncate', 'min-w-0');

        const removeArtistBtn = screen.getByRole('button', { name: '삭제' });
        expect(removeArtistBtn).toHaveClass('shrink-0');

        expect(screen.getByLabelText('개장 시간')).toHaveClass('min-w-0');
        expect(screen.getByLabelText('개연 시간')).toHaveClass('min-w-0');
        expect(screen.getByLabelText('종연 시간')).toHaveClass('min-w-0');
    });
});
