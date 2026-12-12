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

let mockUser: { id: string; role: 'ADMIN' | 'USER' } = { id: 'admin-1', role: 'ADMIN' };

jest.mock('../../context/AuthContext', () => ({
    useAuth: () => ({
        isAuthenticated: true,
        user: mockUser,
    }),
}));

const mockCreateEvent = jest.fn();
const mockUpdateEvent = jest.fn();
const mockCreateModRequest = jest.fn();

let mockEventDetailResponse: { data: Event | undefined; isFetching: boolean } = {
    data: undefined,
    isFetching: false,
};

jest.mock('../../api/generated/events/events', () => ({
    ...jest.requireActual('../../api/generated/events/events'),
    useGetEventsEventId: () => mockEventDetailResponse,
    usePostEvents: () => ({ mutateAsync: mockCreateEvent, isPending: false }),
    usePutEventsEventId: () => ({ mutateAsync: mockUpdateEvent, isPending: false }),
}));

jest.mock('../../api/generated/modification-requests/modification-requests', () => ({
    ...jest.requireActual('../../api/generated/modification-requests/modification-requests'),
    useCreateModificationRequest: () => ({ mutateAsync: mockCreateModRequest, isPending: false }),
}));

let mockVenueSearchResponse: {
    data: Array<{ id?: string; officialName?: string; address?: string; status?: 'PENDING' | 'APPROVED' | 'REJECTED' }>;
    isFetching: boolean;
    isError: boolean;
    refetch: jest.Mock;
} = {
    data: [],
    isFetching: false,
    isError: false,
    refetch: jest.fn(),
};

jest.mock('../../api/generated/venues/venues', () => ({
    ...jest.requireActual('../../api/generated/venues/venues'),
    useGetVenuesSearch: () => mockVenueSearchResponse,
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
        mockUser = { id: 'admin-1', role: 'ADMIN' };
        mockEventDetailResponse = { data: undefined, isFetching: false };
        mockVenueSearchResponse = {
            data: [],
            isFetching: false,
            isError: false,
            refetch: jest.fn(),
        };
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

    it('switches to period inputs and submits start/end dates with daily opening hours', async () => {
        mockCreateEvent.mockResolvedValue({});
        sessionStorage.setItem(
            EVENT_FORM_DRAFT_KEY,
            JSON.stringify({
                title: 'Pop-up Store',
                eventType: 'SINGLE',
                date: '2026-12-01',
                endDate: '2026-12-25',
                doorsOpen: '10:00',
                startTime: '11:00',
                endTime: '20:00',
                venueId: 'v-1',
                venueQuery: 'Shibuya',
                selectedVenue: { id: 'v-1', officialName: 'Shibuya' },
                selectedArtists: [],
                links: [''],
            })
        );

        renderPane({ editingEvent: null });
        expect(screen.getByLabelText('개장 시간')).toBeInTheDocument();
        expect(screen.queryByText('종료일')).not.toBeInTheDocument();

        fireEvent.click(screen.getByRole('radio', { name: '기간 (전시회·팝업 스토어 등)' }));

        expect(screen.queryByLabelText('개장 시간')).not.toBeInTheDocument();
        expect(screen.getByText('시작일')).toBeInTheDocument();
        expect(screen.getByText('종료일')).toBeInTheDocument();
        expect(screen.getByLabelText('개점 시간')).toHaveValue('11:00');
        expect(screen.getByLabelText('폐점 시간')).toHaveValue('20:00');

        fireEvent.click(screen.getByRole('button', { name: i18n.t('buttons.register') }));

        await waitFor(() => expect(mockCreateEvent).toHaveBeenCalledTimes(1));
        const payload = mockCreateEvent.mock.calls[0][0].data;
        expect(payload).toMatchObject({ eventType: 'PERIOD', date: '2026-12-01', endDate: '2026-12-25' });
        expect(payload.openingTime).toBeUndefined();
        expect(payload.startTime).toBe('2026-12-01T02:00:00.000Z');
        expect(payload.endTime).toBe('2026-12-25T11:00:00.000Z');
    });

    it('saves an unchanged event with the same instants in any browser time zone', async () => {
        mockUpdateEvent.mockResolvedValue({});
        const event = {
            id: 'event-1',
            title: 'Morning Live',
            status: 'PENDING',
            eventType: 'SINGLE',
            category: 'LIVE',
            date: '2026-12-02',
            openingTime: '2026-12-01T22:30:00.000Z', // 07:30 on Dec 2 in Japan
            startTime: '2026-12-01T23:00:00.000Z',
            endTime: '2026-12-02T15:30:00.000Z', // 00:30 on Dec 3 in Japan
            venue: { id: 'v-1', officialName: 'Shibuya' },
            artists: [],
            relatedLinks: [],
        } as unknown as Event;
        mockEventDetailResponse = { data: event, isFetching: false };

        renderPane({ editingEvent: event as React.ComponentProps<typeof EventFormPane>['editingEvent'] });
        expect(screen.getByLabelText('개장 시간')).toHaveValue('07:30');
        fireEvent.click(screen.getByRole('button', { name: i18n.t('event.updateButton', i18n.t('buttons.update', 'Update')) }));

        await waitFor(() => expect(mockUpdateEvent).toHaveBeenCalledTimes(1));
        expect(mockUpdateEvent.mock.calls[0][0].data).toMatchObject({
            date: event.date,
            openingTime: event.openingTime,
            startTime: event.startTime,
            endTime: event.endTime,
        });
    });

    it('submits the selected category and restores it from the draft', async () => {
        mockCreateEvent.mockResolvedValue({});
        sessionStorage.setItem(
            EVENT_FORM_DRAFT_KEY,
            JSON.stringify({
                title: 'Live',
                eventType: 'SINGLE',
                category: 'FAN_MEETING',
                date: '2026-12-01',
                venueId: 'v-1',
                venueQuery: 'Shibuya',
                selectedVenue: { id: 'v-1', officialName: 'Shibuya' },
                selectedArtists: [],
                links: [''],
            })
        );

        renderPane({ editingEvent: null });
        expect(screen.getByRole('radio', { name: '팬미팅' })).toHaveAttribute('aria-checked', 'true');

        fireEvent.click(screen.getByRole('radio', { name: '뮤지컬' }));
        fireEvent.click(screen.getByRole('button', { name: i18n.t('buttons.register') }));

        await waitFor(() => expect(mockCreateEvent).toHaveBeenCalledTimes(1));
        expect(mockCreateEvent.mock.calls[0][0].data).toMatchObject({ category: 'MUSICAL' });
    });

    it('defaults to OTHER for new events and loads the category in edit mode', () => {
        const { unmount } = renderPane({ editingEvent: null });
        expect(screen.getByRole('radio', { name: '기타' })).toHaveAttribute('aria-checked', 'true');
        unmount();

        renderPane({
            editingEvent: { id: 'e-1', title: 'Show', category: 'PLAY', date: '2026-12-01', status: 'PENDING' } as EventSummary,
        });
        expect(screen.getByRole('radio', { name: '연극' })).toHaveAttribute('aria-checked', 'true');
    });

    describe('modification request for an approved event', () => {
        const approvedEvent: Event = {
            id: 'evt-approved',
            title: 'Official Show',
            category: 'MUSICAL',
            date: '2026-12-01',
            venue: { id: 'v-1', officialName: 'Tokyo Dome' },
            artists: [],
            relatedLinks: [],
            status: 'APPROVED',
        };

        beforeEach(() => {
            mockUser = { id: 'user-1', role: 'USER' };
            mockCreateModRequest.mockResolvedValue({});
            mockEventDetailResponse = { data: approvedEvent, isFetching: false };
        });

        it('proposes only the category when just the category changes', async () => {
            renderPane({ editingEvent: { id: approvedEvent.id, title: approvedEvent.title, status: 'APPROVED' } as EventSummary });

            fireEvent.click(screen.getByRole('radio', { name: '라이브' }));
            fireEvent.click(screen.getByRole('button', { name: i18n.t('modRequest.submitButton') }));

            await waitFor(() => expect(mockCreateModRequest).toHaveBeenCalledTimes(1));
            expect(mockCreateModRequest.mock.calls[0][0].data).toEqual({
                entityType: 'EVENT',
                entityId: approvedEvent.id,
                proposedData: { category: 'LIVE' },
            });
        });

        it('omits the category when it is unchanged', async () => {
            renderPane({ editingEvent: { id: approvedEvent.id, title: approvedEvent.title, status: 'APPROVED' } as EventSummary });

            fireEvent.change(screen.getByDisplayValue('Official Show'), { target: { value: 'Renamed Show' } });
            fireEvent.click(screen.getByRole('button', { name: i18n.t('modRequest.submitButton') }));

            await waitFor(() => expect(mockCreateModRequest).toHaveBeenCalledTimes(1));
            expect(mockCreateModRequest.mock.calls[0][0].data.proposedData).toEqual({ title: 'Renamed Show' });
        });
    });

    it('disables the event type toggle in edit mode', () => {
        renderPane({
            editingEvent: {
                id: 'e-1',
                title: 'Exhibition',
                eventType: 'PERIOD',
                date: '2026-12-01',
                endDate: '2026-12-25',
                status: 'PENDING',
            } as EventSummary,
        });
        expect(screen.getByRole('radio', { name: '기간 (전시회·팝업 스토어 등)' })).toBeDisabled();
        expect(screen.getByRole('radio', { name: '기간 (전시회·팝업 스토어 등)' })).toHaveAttribute('aria-checked', 'true');
        expect(screen.getByText('종료일')).toBeInTheDocument();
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

    it('offers times in 10-minute steps and keeps an existing off-step time', () => {
        sessionStorage.setItem(
            EVENT_FORM_DRAFT_KEY,
            JSON.stringify({ title: 'Live', date: '2026-12-20', doorsOpen: '', startTime: '18:15', endTime: '20:30' })
        );

        renderPane({ editingEvent: null });

        const optionValues = (label: string) =>
            Array.from((screen.getByLabelText(label) as HTMLSelectElement).options).map((o) => o.value);

        const doorsOpenOptions = optionValues('개장 시간');
        expect(doorsOpenOptions).toHaveLength(1 + 144);
        expect(doorsOpenOptions.slice(0, 4)).toEqual(['', '00:00', '00:10', '00:20']);
        expect(doorsOpenOptions.at(-1)).toBe('23:50');
        expect(doorsOpenOptions.every((v) => v === '' || v.endsWith('0'))).toBe(true);

        expect(screen.getByLabelText('개연 시간')).toHaveValue('18:15');
        expect(optionValues('개연 시간')).toContain('18:15');
        expect(screen.getByLabelText('종연 시간')).toHaveValue('20:30');

        fireEvent.change(screen.getByLabelText('개장 시간'), { target: { value: '17:40' } });
        expect(screen.getByLabelText('개장 시간')).toHaveValue('17:40');
    });

    it('treats full-width and half-width venue names as exact match and hides add-venue button', async () => {
        mockVenueSearchResponse = {
            data: [{ id: 'v-karena', officialName: 'Ｋアリーナ横浜', address: 'Yokohama', status: 'APPROVED' }],
            isFetching: false,
            isError: false,
            refetch: jest.fn(),
        };

        renderPane({ editingEvent: null, initialDate: '2026-11-27' });

        const venueInput = screen.getByLabelText('회장');
        fireEvent.change(venueInput, { target: { value: 'Kアリーナ横浜' } });

        expect(await screen.findByText('Ｋアリーナ横浜')).toBeInTheDocument();
        expect(screen.queryByText(/회장 추가/)).not.toBeInTheDocument();
    });

    it('hides add-venue button on search error and ignores Enter during IME composition', async () => {
        mockVenueSearchResponse = {
            data: [],
            isFetching: false,
            isError: true,
            refetch: jest.fn(),
        };

        renderPane({ editingEvent: null, initialDate: '2026-11-27' });
        const venueInput = screen.getByLabelText('회장') as HTMLInputElement;

        fireEvent.change(venueInput, { target: { value: 'Kアリーナ横浜' } });
        expect(await screen.findByText(/다시 시도/)).toBeInTheDocument();
        expect(screen.queryByText(/회장 추가/)).not.toBeInTheDocument();

        // IME composition: Enter while composing must not open VenueFormPane; compositionEnd syncs final text
        mockVenueSearchResponse = {
            data: [{ id: 'v-karena', officialName: 'Ｋアリーナ横浜', address: 'Yokohama', status: 'APPROVED' }],
            isFetching: false,
            isError: false,
            refetch: jest.fn(),
        };
        fireEvent.compositionStart(venueInput);
        fireEvent.keyDown(venueInput, { key: 'Enter' });
        expect(screen.queryByText('신규 회장 등록')).not.toBeInTheDocument();

        fireEvent.compositionEnd(venueInput, { currentTarget: { value: 'Ｋアリーナ横浜' }, target: { value: 'Ｋアリーナ横浜' } });
        await waitFor(() => {
            expect(venueInput.value).toBe('Ｋアリーナ横浜');
        });
        expect(await screen.findByText('Ｋアリーナ横浜')).toBeInTheDocument();
    });
});
