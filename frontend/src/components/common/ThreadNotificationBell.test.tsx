import { fireEvent, render, screen } from '@testing-library/react';
import '@testing-library/jest-dom';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { I18nextProvider } from 'react-i18next';
import i18n from '../../i18n/config';
import { ThreadNotificationBell } from './ThreadNotificationBell';
import type { UserNotificationListResponse } from '../../api/generated/model';

const mockNavigate = jest.fn();
let mockIsAuthenticated = true;

jest.mock('react-router-dom', () => ({
    useNavigate: () => mockNavigate,
}));

jest.mock('../../context/AuthContext', () => ({
    useAuth: () => ({ isAuthenticated: mockIsAuthenticated }),
}));

let mockData: UserNotificationListResponse | undefined;
const mockMarkRead = jest.fn();

jest.mock('../../api/generated/user/user', () => ({
    getListMyNotificationsQueryKey: () => ['/users/me/notifications'],
    useListMyNotifications: () => ({ data: mockData, isLoading: false, isError: false, refetch: jest.fn() }),
    useMarkMyNotificationsRead: () => ({ isPending: false, mutate: mockMarkRead }),
}));

const actor = { id: 'u1', displayName: 'イベマちゃん', level: 1, isAdmin: false, isBot: true };

function renderBell() {
    const client = new QueryClient();
    return render(
        <QueryClientProvider client={client}>
            <I18nextProvider i18n={i18n}>
                <ThreadNotificationBell />
            </I18nextProvider>
        </QueryClientProvider>,
    );
}

describe('ThreadNotificationBell', () => {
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
        mockIsAuthenticated = true;
        await i18n.changeLanguage('ko');
        mockData = {
            unreadCount: 1,
            fetchedAt: '2026-12-10T06:00:00Z',
            notifications: [
                {
                    id: 'n1',
                    kind: 'THREAD_REPLY',
                    actor,
                    eventId: 'event-1',
                    eventTitle: 'Winter Fes',
                    threadId: 't1',
                    replyId: 'r1',
                    content: 'ありがとう！',
                    isRead: false,
                    createdAt: '2026-12-10T05:00:00Z',
                },
                {
                    id: 'n2',
                    kind: 'MENTION',
                    actor: null,
                    eventId: 'event-2',
                    eventTitle: 'Dome Tour',
                    threadId: 't2',
                    replyId: null,
                    content: '@me hi',
                    isRead: true,
                    createdAt: '2026-12-09T05:00:00Z',
                },
            ],
        };
    });

    it('renders nothing when logged out', () => {
        mockIsAuthenticated = false;
        const { container } = renderBell();
        expect(container).toBeEmptyDOMElement();
    });

    it('shows the unread badge, describes each notification and opens its event', () => {
        renderBell();
        expect(screen.getByTestId('thread-notification-unread-badge')).toHaveTextContent('1');

        fireEvent.click(screen.getByRole('button', { name: '답글·멘션' }));
        expect(screen.getByText('イベマちゃん님이 내 스레드에 답글을 달았어요')).toBeInTheDocument();
        expect(screen.getByText('탈퇴한 사용자님이 나를 멘션했어요', { exact: false })).toBeInTheDocument();
        expect(screen.getAllByTestId('bot-avatar')).toHaveLength(1);

        fireEvent.click(screen.getByText('ありがとう！'));
        expect(mockNavigate).toHaveBeenCalledWith('/?eventId=event-1');
    });

    it('marks everything up to fetchedAt as read', () => {
        renderBell();
        fireEvent.click(screen.getByRole('button', { name: '답글·멘션' }));
        fireEvent.click(screen.getByRole('button', { name: /모두 읽음/ }));
        expect(mockMarkRead).toHaveBeenCalledWith({ data: { readBefore: '2026-12-10T06:00:00Z' } });
    });

    it('describes report notifications for admins', () => {
        mockData = {
            unreadCount: 1,
            fetchedAt: '2026-12-10T06:00:00Z',
            notifications: [
                {
                    id: 'n3',
                    kind: 'REPORT',
                    actor,
                    eventId: 'event-1',
                    eventTitle: 'Winter Fes',
                    threadId: 't1',
                    replyId: 'r1',
                    content: 'spam',
                    isRead: false,
                    createdAt: '2026-12-10T05:00:00Z',
                },
            ],
        };
        renderBell();
        fireEvent.click(screen.getByRole('button', { name: '답글·멘션' }));
        expect(screen.getByText('イベマちゃん님이 글을 신고했어요')).toBeInTheDocument();
    });
});
