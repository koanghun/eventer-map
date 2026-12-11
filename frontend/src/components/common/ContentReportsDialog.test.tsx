import { fireEvent, render, screen } from '@testing-library/react';
import '@testing-library/jest-dom';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { I18nextProvider } from 'react-i18next';
import i18n from '../../i18n/config';
import ContentReportsDialog from './ContentReportsDialog';
import type { ContentReport, ContentReportListResponse, ListContentReportsParams } from '../../api/generated/model';

const mockNavigate = jest.fn();
jest.mock('react-router-dom', () => ({ useNavigate: () => mockNavigate }));
jest.mock('../../api/generated/user/user', () => ({
    getListMyNotificationsQueryKey: () => ['/users/me/notifications'],
    useDeleteUserProfileImage: () => ({ mutate: jest.fn(), isPending: false }),
}));

let mockData: ContentReportListResponse | undefined;
const mockListParams = jest.fn();
const mockDismiss = jest.fn();
const mockDeleteThread = jest.fn();
const mockDeleteReply = jest.fn();

jest.mock('../../api/generated/threads/threads', () => ({
    getListContentReportsQueryKey: () => ['/content-reports'],
    getListEventThreadsQueryKey: (eventId: string) => [`/events/${eventId}/threads`],
    getListEventThreadRepliesQueryKey: (threadId: string) => [`/event-threads/${threadId}/replies`],
    useListContentReports: (params: ListContentReportsParams) => {
        mockListParams(params);
        return { data: mockData, isLoading: false, isError: false, refetch: jest.fn() };
    },
    useDismissContentReport: () => ({ isPending: false, mutate: mockDismiss }),
    useDeleteEventThread: () => ({ isPending: false, mutate: mockDeleteThread }),
    useDeleteEventThreadReply: () => ({ isPending: false, mutate: mockDeleteReply }),
}));

const person = (name: string) => ({ id: name, displayName: name, level: 1, isAdmin: false, isBot: name === 'イベマちゃん' });
const report = (over: Partial<ContentReport>): ContentReport => ({
    id: 'rep1',
    targetKind: 'REPLY',
    threadId: 't1',
    replyId: 'r1',
    eventId: 'e1',
    eventTitle: 'Winter Fes',
    targetContent: 'spam spam',
    targetAuthor: person('spammer'),
    reporter: person('イベマちゃん'),
    reason: 'SPAM',
    note: 'マネちゃん〜',
    status: 'OPEN',
    createdAt: '2026-12-10T00:00:00Z',
    ...over,
});

function renderDialog(client = new QueryClient()) {
    return render(
        <QueryClientProvider client={client}>
            <I18nextProvider i18n={i18n}>
                <ContentReportsDialog open onOpenChange={jest.fn()} />
            </I18nextProvider>
        </QueryClientProvider>,
    );
}

describe('ContentReportsDialog', () => {
    beforeEach(async () => {
        jest.clearAllMocks();
        await i18n.changeLanguage('ko');
    });

    it('shows open reports and deletes the reported reply or dismisses', () => {
        mockData = { reports: [report({})] };
        renderDialog();
        expect(mockListParams).toHaveBeenLastCalledWith({ status: 'OPEN', limit: 50 });
        expect(screen.getByText('spam spam')).toBeInTheDocument();
        expect(screen.getByText('マネちゃん〜')).toBeInTheDocument();
        expect(screen.getByText('스팸·광고')).toBeInTheDocument();

        fireEvent.click(screen.getByRole('button', { name: '글 삭제' }));
        expect(mockDeleteReply).toHaveBeenCalledWith({ replyId: 'r1' }, expect.objectContaining({ onSuccess: expect.any(Function) }));
        expect(mockDeleteThread).not.toHaveBeenCalled();

        fireEvent.click(screen.getByRole('button', { name: '기각' }));
        expect(mockDismiss).toHaveBeenCalledWith({ reportId: 'rep1' });
    });

    it('refreshes the event threads, the replies and the notifications after deleting', () => {
        mockData = { reports: [report({})] };
        const client = new QueryClient();
        const invalidate = jest.spyOn(client, 'invalidateQueries');
        renderDialog(client);
        fireEvent.click(screen.getByRole('button', { name: '글 삭제' }));
        mockDeleteReply.mock.calls[0][1].onSuccess();
        const keys = invalidate.mock.calls.map(([filters]) => (filters as { queryKey: unknown[] }).queryKey[0]);
        expect(keys).toEqual(expect.arrayContaining(['/events/e1/threads', '/event-threads/t1/replies', '/users/me/notifications']));
    });

    it('deletes a reported thread through the thread API', () => {
        mockData = { reports: [report({ targetKind: 'THREAD', replyId: null })] };
        renderDialog();
        fireEvent.click(screen.getByRole('button', { name: '글 삭제' }));
        expect(mockDeleteThread).toHaveBeenCalledWith({ threadId: 't1' }, expect.objectContaining({ onSuccess: expect.any(Function) }));
    });

    it('offers only dismissal when the post is already gone, and none for handled reports', () => {
        mockData = { reports: [report({ replyId: null })] };
        const { unmount } = renderDialog();
        expect(screen.getByText(/이미 삭제된 글/)).toBeInTheDocument();
        expect(screen.queryByRole('button', { name: '글 삭제' })).not.toBeInTheDocument();
        expect(screen.getByRole('button', { name: '기각' })).toBeInTheDocument();
        unmount();

        mockData = { reports: [report({ status: 'DISMISSED' })] };
        renderDialog();
        fireEvent.click(screen.getByRole('tab', { name: '기각' }));
        expect(mockListParams).toHaveBeenLastCalledWith({ status: 'DISMISSED', limit: 50 });
        expect(screen.queryByRole('button', { name: '글 삭제' })).not.toBeInTheDocument();
    });

    it('opens the event of a report', () => {
        mockData = { reports: [report({})] };
        renderDialog();
        fireEvent.click(screen.getByRole('button', { name: 'Winter Fes' }));
        expect(mockNavigate).toHaveBeenCalledWith('/?eventId=e1');
    });
});
