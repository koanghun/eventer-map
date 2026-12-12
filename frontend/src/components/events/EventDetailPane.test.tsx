import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import '@testing-library/jest-dom';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { I18nextProvider } from 'react-i18next';
import i18n from '../../i18n/config';
import EventDetailPane from './EventDetailPane';
import { useEventStore } from '../../store/useEventStore';

jest.mock('../../context/AuthContext', () => ({
    useAuth: () => ({ isAuthenticated: true, user: { id: 'u1', role: 'USER' } }),
}));
jest.mock('./EventThreadSection', () => () => null);
jest.mock('./UltraOrangeSection', () => () => null);
jest.mock('../common/CreditVoteSection', () => ({ CreditVoteSection: () => null }));
jest.mock('../common/ModificationRequestsSection', () => ({ ModificationRequestsSection: () => null }));

const mockAddEvent = jest.fn();
const mockRemoveEvent = jest.fn();
jest.mock('../../hooks/useGoogleCalendarSync', () => ({
    useGoogleCalendarSync: () => ({
        isAvailable: true,
        isAutoSyncEnabled: true,
        addEvent: mockAddEvent,
        removeEvent: mockRemoveEvent,
    }),
}));

let mockStatus = 0;
jest.mock('../../api/generated/user/user', () => ({
    ...jest.requireActual('../../api/generated/user/user'),
    useGetUsersMeEvents: () => ({ data: mockStatus ? [{ eventId: 'evt-1', status: mockStatus }] : [] }),
}));

let mockRelatedLinks: string[] = [];
const mockMutateAsync = jest.fn();
jest.mock('../../api/generated/events/events', () => ({
    ...jest.requireActual('../../api/generated/events/events'),
    useGetEventsEventId: () => ({
        data: { id: 'evt-1', title: '冬の定期公演', date: '2026-12-20', status: 'APPROVED', relatedLinks: mockRelatedLinks },
        isLoading: false,
    }),
    usePutEventsEventIdAction: () => ({ isPending: false, mutateAsync: mockMutateAsync }),
}));

describe('EventDetailPane', () => {
    beforeEach(async () => {
        jest.clearAllMocks();
        mockMutateAsync.mockResolvedValue(undefined);
        mockStatus = 0;
        mockRelatedLinks = [];
        useEventStore.setState({ selectedEvent: { id: 'evt-1', title: '冬の定期公演' } });
        await i18n.changeLanguage('ko');
    });
    afterEach(cleanup);

    const renderPane = () =>
        render(
            <QueryClientProvider client={new QueryClient()}>
                <I18nextProvider i18n={i18n}>
                    <EventDetailPane />
                </I18nextProvider>
            </QueryClientProvider>
        );
    const expectSaved = (status: number) =>
        expect(mockMutateAsync.mock.calls).toEqual([[{ eventId: 'evt-1', data: { status } }]]);

    it('releases a bookmark without attending or touching the calendar', () => {
        mockStatus = 1;
        renderPane();
        fireEvent.click(screen.getByRole('button', { name: '해제' }));
        expectSaved(0);
        expect(mockAddEvent).not.toHaveBeenCalled();
        expect(mockRemoveEvent).not.toHaveBeenCalled();
    });

    it('bookmarks without touching the calendar', () => {
        renderPane();
        fireEvent.click(screen.getByRole('button', { name: '체크' }));
        expectSaved(1);
        expect(mockAddEvent).not.toHaveBeenCalled();
    });

    it.each([0, 1])('attends directly from status %i and adds to the calendar', (status) => {
        mockStatus = status;
        renderPane();
        fireEvent.click(screen.getByRole('button', { name: '참가' }));
        expectSaved(2);
        expect(mockAddEvent).toHaveBeenCalledTimes(1);
    });

    it('offers only release while attending and removes it from the calendar', () => {
        mockStatus = 2;
        renderPane();
        expect(screen.queryByRole('button', { name: '참가' })).not.toBeInTheDocument();
        expect(screen.queryByRole('button', { name: '체크' })).not.toBeInTheDocument();
        fireEvent.click(screen.getByRole('button', { name: '해제' }));
        expectSaved(0);
        expect(mockRemoveEvent).toHaveBeenCalledWith('evt-1', expect.anything());
    });

    it('links the title to the first safe related link', () => {
        mockRelatedLinks = ['javascript:alert(1)', 'https://example.com/live', 'https://example.com/other'];
        renderPane();
        expect(screen.getByRole('link', { name: '冬の定期公演' })).toHaveAttribute('href', 'https://example.com/live');
    });

    it('keeps the title as plain text without a safe link', () => {
        mockRelatedLinks = ['javascript:alert(1)'];
        renderPane();
        expect(screen.getByRole('heading', { name: '冬の定期公演' })).toBeInTheDocument();
        expect(screen.queryByRole('link', { name: '冬の定期公演' })).not.toBeInTheDocument();
    });
});
