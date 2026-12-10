import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import '@testing-library/jest-dom';
import { QueryClient, QueryClientProvider, type InfiniteData } from '@tanstack/react-query';
import { I18nextProvider } from 'react-i18next';
import { ko } from 'date-fns/locale';
import i18n from '../../i18n/config';
import EventThreadReplies from './EventThreadReplies';
import type {
    EventThread,
    EventThreadListResponse,
    EventThreadReply,
    EventThreadReplyListResponse,
} from '../../api/generated/model';

const mockList = jest.fn();
const mockCreate = jest.fn();
const mockDelete = jest.fn();

jest.mock('../../api/generated/threads/threads', () => ({
    getListEventThreadRepliesQueryKey: (threadId: string, params?: unknown) => [`/event-threads/${threadId}/replies`, params],
    listEventThreadReplies: (...args: unknown[]) => mockList(...args),
    useCreateEventThreadReply: (options: any) => ({
        isPending: false,
        mutate: (vars: any) => {
            mockCreate(vars);
            options.mutation.onSuccess(mockCreatedReply, vars);
        },
    }),
    useDeleteEventThreadReply: (options: any) => ({
        isPending: false,
        variables: undefined,
        mutate: (vars: any) => {
            mockDelete(vars);
            options.mutation.onSuccess(undefined, vars);
        },
    }),
}));

const author = { id: 'u1', displayName: 'alice', level: 3, isAdmin: false, isBot: false };
const reply = (id: string, content: string, isMine = false): EventThreadReply => ({
    id,
    threadId: 't1',
    author,
    content,
    isMine,
    createdAt: '2026-12-10T00:00:00Z',
});
const mockCreatedReply = reply('r-new', 'new reply', true);

const thread: EventThread = {
    id: 't1',
    eventId: 'e1',
    content: 'thread',
    recommendCount: 0,
    replyCount: 1,
    isRecommended: false,
    isMine: false,
    createdAt: '2026-12-10T00:00:00Z',
    updatedAt: '2026-12-10T00:00:00Z',
};
const threadsQueryKey = ['/events/e1/threads', { limit: 20 }];
const repliesKey = ['/event-threads/t1/replies', { limit: 20 }];

function setup(firstPage: EventThreadReplyListResponse) {
    mockList.mockResolvedValue(firstPage);
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    client.setQueryData<InfiniteData<EventThreadListResponse, string | undefined>>(threadsQueryKey, {
        pages: [{ threads: [thread] }],
        pageParams: [undefined],
    });
    render(
        <QueryClientProvider client={client}>
            <I18nextProvider i18n={i18n}>
                <EventThreadReplies thread={thread} isAuthenticated threadsQueryKey={threadsQueryKey} dateLocale={ko} />
            </I18nextProvider>
        </QueryClientProvider>,
    );
    const replyCount = () =>
        client.getQueryData<InfiniteData<EventThreadListResponse>>(threadsQueryKey)?.pages[0].threads[0].replyCount;
    const cachedReplies = () =>
        client.getQueryData<InfiniteData<EventThreadReplyListResponse>>(repliesKey)?.pages.flatMap((p) => p.replies.map((r) => r.id));
    return { replyCount, cachedReplies };
}

function submitReply(text: string) {
    fireEvent.change(screen.getByRole('textbox'), { target: { value: text } });
    fireEvent.click(screen.getByRole('button', { name: '답글' }));
}

describe('EventThreadReplies', () => {
    beforeEach(async () => {
        jest.clearAllMocks();
        await i18n.changeLanguage('ko');
    });

    it('appends a new reply on the last page and bumps replyCount', async () => {
        const { replyCount, cachedReplies } = setup({ replies: [reply('r1', 'first')], nextCursor: null });
        expect(await screen.findByText('first')).toBeInTheDocument();

        submitReply('  new reply  ');
        expect(mockCreate).toHaveBeenCalledWith({ threadId: 't1', data: { content: 'new reply' } });
        await waitFor(() => expect(cachedReplies()).toEqual(['r1', 'r-new']));
        expect(replyCount()).toBe(2);
    });

    it('does not append when more pages remain, but still bumps replyCount', async () => {
        const { replyCount, cachedReplies } = setup({ replies: [reply('r1', 'first')], nextCursor: 'next' });
        await screen.findByText('first');

        submitReply('new reply');
        await waitFor(() => expect(replyCount()).toBe(2));
        expect(cachedReplies()).toEqual(['r1']);
    });

    it('removes a deleted reply and decrements replyCount', async () => {
        const { replyCount, cachedReplies } = setup({ replies: [reply('r1', 'mine', true)], nextCursor: null });
        await screen.findByText('mine');

        fireEvent.click(screen.getByRole('button', { name: '답글 삭제' }));
        fireEvent.click(screen.getByRole('button', { name: '삭제' }));
        expect(mockDelete).toHaveBeenCalledWith({ replyId: 'r1' });
        await waitFor(() => expect(cachedReplies()).toEqual([]));
        expect(replyCount()).toBe(0);
    });

    it('prefills an @mention for nicknames without spaces only', async () => {
        setup({
            replies: [reply('r1', 'a'), { ...reply('r2', 'b'), author: { ...author, id: 'u2', displayName: 'has space' } }],
            nextCursor: null,
        });
        await screen.findByText('a');
        const mentionButtons = screen.getAllByRole('button', { name: '이 사람에게 답하기' });
        expect(mentionButtons).toHaveLength(1);
        fireEvent.click(mentionButtons[0]);
        expect(screen.getByRole('textbox')).toHaveValue('@alice ');
    });
});
