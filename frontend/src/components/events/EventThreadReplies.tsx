import { useState, type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { useInfiniteQuery, useQueryClient, type InfiniteData, type QueryKey } from '@tanstack/react-query';
import { formatDistanceToNow, isValid, parseISO, type Locale } from 'date-fns';
import { CornerDownRight, Flag, Loader2, Trash2 } from 'lucide-react';
import { toast } from '../../store/useToastStore';
import { cn } from '../../lib/utils';
import { Button } from '../ui/button';
import {
    getListEventThreadRepliesQueryKey,
    listEventThreadReplies,
    useCreateEventThreadReply,
    useDeleteEventThreadReply,
} from '../../api/generated/threads/threads';
import type {
    EventThread,
    EventThreadListResponse,
    EventThreadReply,
    EventThreadReplyListResponse,
} from '../../api/generated/model';
import LevelBadge from '../common/LevelBadge';
import UserAvatar from '../common/UserAvatar';
import { botNameClassName } from '../../lib/userLevel';
import { mentionCandidatesFrom } from '../../lib/mention';
import MentionTextarea from './MentionTextarea';
import ReportDialog, { type ReportTarget } from './ReportDialog';

// 백엔드(service.MaxThreadContentLength) 및 OpenAPI maxLength 와 동일
const MAX_CONTENT_LENGTH = 1000;
const PAGE_SIZE = 20;

type ReplyPages = InfiniteData<EventThreadReplyListResponse, string | undefined>;
type ThreadPages = InfiniteData<EventThreadListResponse, string | undefined>;

interface EventThreadRepliesProps {
    thread: EventThread;
    isAuthenticated: boolean;
    threadsQueryKey: QueryKey;
    dateLocale: Locale;
}

export default function EventThreadReplies({ thread, isAuthenticated, threadsQueryKey, dateLocale }: EventThreadRepliesProps) {
    const { t } = useTranslation();
    const queryClient = useQueryClient();
    const [content, setContent] = useState('');
    const [reportTarget, setReportTarget] = useState<ReportTarget | null>(null);
    const repliesQueryKey = getListEventThreadRepliesQueryKey(thread.id, { limit: PAGE_SIZE });

    const repliesQuery = useInfiniteQuery({
        queryKey: repliesQueryKey,
        queryFn: ({ pageParam, signal }) =>
            listEventThreadReplies(thread.id, { limit: PAGE_SIZE, cursor: pageParam }, undefined, signal),
        initialPageParam: undefined as string | undefined,
        getNextPageParam: (lastPage: EventThreadReplyListResponse) => lastPage.nextCursor ?? undefined,
    });

    const replies = repliesQuery.data?.pages.flatMap((page) => page.replies) ?? [];

    const bumpReplyCount = (delta: number) => {
        queryClient.setQueryData<ThreadPages>(threadsQueryKey, (old) =>
            old && {
                ...old,
                pages: old.pages.map((page) => ({
                    ...page,
                    threads: page.threads.map((item) =>
                        item.id === thread.id ? { ...item, replyCount: Math.max(0, item.replyCount + delta) } : item,
                    ),
                })),
            },
        );
    };

    const createMutation = useCreateEventThreadReply({
        mutation: {
            onSuccess: (created) => {
                setContent('');
                // 마지막 페이지를 다 불러온 경우에만 끝에 붙인다 (아니면 '더 보기'로 이어서 받는다)
                if (!repliesQuery.hasNextPage) {
                    queryClient.setQueryData<ReplyPages>(repliesQueryKey, (old) => {
                        if (!old || old.pages.length === 0) return old;
                        const pages = [...old.pages];
                        const last = pages[pages.length - 1];
                        pages[pages.length - 1] = { ...last, replies: [...last.replies, created] };
                        return { ...old, pages };
                    });
                }
                bumpReplyCount(1);
            },
            onError: (err) => {
                toast.apiError(err, t('eventDetail.thread.reply.createFailed', 'Failed to post reply.'));
            },
        },
    });

    const deleteMutation = useDeleteEventThreadReply({
        mutation: {
            onSuccess: (_data, { replyId }) => {
                queryClient.setQueryData<ReplyPages>(repliesQueryKey, (old) =>
                    old && {
                        ...old,
                        pages: old.pages.map((page) => ({
                            ...page,
                            replies: page.replies.filter((r) => r.id !== replyId),
                        })),
                    },
                );
                bumpReplyCount(-1);
                toast.success(t('eventDetail.thread.reply.deleted', 'Reply deleted.'));
            },
            onError: (err) => {
                toast.apiError(err, t('eventDetail.thread.reply.deleteFailed', 'Failed to delete reply.'));
            },
        },
    });

    const isOverLimit = content.length > MAX_CONTENT_LENGTH;
    const canSubmit = content.trim().length > 0 && !isOverLimit && !createMutation.isPending;

    const handleSubmit = (e: FormEvent) => {
        e.preventDefault();
        if (!canSubmit) return;
        createMutation.mutate({ threadId: thread.id, data: { content: content.trim() } });
    };

    const handleMention = (name: string) => {
        setContent((prev) => (prev.includes(`@${name}`) ? prev : `@${name} ${prev}`));
    };

    return (
        <div className="mt-2.5 border-l-2 border-border/70 pl-3 space-y-2.5">
            {repliesQuery.isLoading ? (
                <div className="flex items-center py-2 text-xs text-muted-foreground">
                    <Loader2 className="w-3.5 h-3.5 mr-1.5 animate-spin" />
                    {t('eventDetail.thread.reply.loading', 'Loading replies...')}
                </div>
            ) : repliesQuery.isError ? (
                <div className="flex items-center gap-2 text-xs text-muted-foreground">
                    {t('eventDetail.thread.reply.loadFailed', 'Failed to load replies.')}
                    <Button type="button" variant="outline" size="sm" className="h-7 px-2 text-xs" onClick={() => repliesQuery.refetch()}>
                        {t('eventDetail.thread.retry', 'Retry')}
                    </Button>
                </div>
            ) : (
                <>
                    {replies.length > 0 && (
                        <ul className="space-y-2">
                            {replies.map((reply) => (
                                <ReplyItem
                                    key={reply.id}
                                    reply={reply}
                                    dateLocale={dateLocale}
                                    canMention={isAuthenticated}
                                    isDeleting={deleteMutation.isPending && deleteMutation.variables?.replyId === reply.id}
                                    onMention={handleMention}
                                    onReport={() => setReportTarget({ kind: 'reply', id: reply.id })}
                                    onDelete={() => deleteMutation.mutate({ replyId: reply.id })}
                                />
                            ))}
                        </ul>
                    )}
                    {repliesQuery.hasNextPage && (
                        <Button
                            type="button"
                            variant="ghost"
                            size="sm"
                            className="h-7 px-2 text-xs"
                            disabled={repliesQuery.isFetchingNextPage}
                            onClick={() => repliesQuery.fetchNextPage()}
                        >
                            {repliesQuery.isFetchingNextPage && <Loader2 className="w-3 h-3 animate-spin" />}
                            {t('eventDetail.thread.reply.loadMore', 'More replies')}
                        </Button>
                    )}
                </>
            )}

            {isAuthenticated ? (
                <form onSubmit={handleSubmit} className="space-y-1.5">
                    <MentionTextarea
                        value={content}
                        onValueChange={setContent}
                        candidates={mentionCandidatesFrom([thread, ...[...replies].reverse()])}
                        placeholder={t('eventDetail.thread.reply.placeholder', 'Write a reply. Use @nickname to mention someone.')}
                        aria-label={t('eventDetail.thread.reply.placeholder', 'Write a reply. Use @nickname to mention someone.')}
                        maxLength={MAX_CONTENT_LENGTH}
                        rows={2}
                        className="resize-none text-sm"
                        disabled={createMutation.isPending}
                        onKeyDown={(e) => {
                            if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) handleSubmit(e);
                        }}
                    />
                    <div className="flex items-center justify-between">
                        <span className={cn('text-xs', isOverLimit ? 'text-destructive' : 'text-muted-foreground')}>
                            {content.length} / {MAX_CONTENT_LENGTH}
                        </span>
                        <Button type="submit" size="sm" className="h-7 px-2.5 text-xs" disabled={!canSubmit}>
                            {createMutation.isPending && <Loader2 className="w-3 h-3 animate-spin" />}
                            {t('eventDetail.thread.reply.submit', 'Reply')}
                        </Button>
                    </div>
                </form>
            ) : (
                <p className="text-xs text-muted-foreground">
                    {t('eventDetail.thread.reply.loginToWrite', 'Log in to reply.')}
                </p>
            )}
            <ReportDialog target={reportTarget} onClose={() => setReportTarget(null)} />
        </div>
    );
}

interface ReplyItemProps {
    reply: EventThreadReply;
    dateLocale: Locale;
    canMention: boolean;
    isDeleting: boolean;
    onMention: (name: string) => void;
    onReport: () => void;
    onDelete: () => void;
}

function ReplyItem({ reply, dateLocale, canMention, isDeleting, onMention, onReport, onDelete }: ReplyItemProps) {
    const { t } = useTranslation();
    const [confirmingDelete, setConfirmingDelete] = useState(false);
    const createdAt = parseISO(reply.createdAt);
    const relativeTime = isValid(createdAt) ? formatDistanceToNow(createdAt, { addSuffix: true, locale: dateLocale }) : '';
    const authorName = reply.author?.displayName || t('eventDetail.thread.unknownAuthor', 'Deleted user');
    const mentionName = mentionCandidatesFrom([reply])[0]?.name;

    return (
        <li className="text-sm">
            <div className="flex items-center gap-2 text-xs text-muted-foreground mb-0.5 min-w-0">
                <CornerDownRight className="w-3 h-3 shrink-0" />
                {reply.author && <LevelBadge level={reply.author.level} isAdmin={reply.author.isAdmin} isBot={reply.author.isBot} />}
                <span className={cn('font-semibold truncate min-w-0', reply.author ? 'text-foreground' : 'italic', reply.author?.isBot && botNameClassName)}>{authorName}</span>
                {relativeTime && (
                    <time dateTime={reply.createdAt} title={createdAt.toLocaleString()} className="shrink-0">
                        · {relativeTime}
                    </time>
                )}
            </div>
            <div className="mt-1 flex items-start gap-2.5">
                <UserAvatar name={reply.author?.displayName} imageUrl={reply.author?.profileImageUrl} isBot={reply.author?.isBot} className="w-10 h-10 text-base" />
                <p className="flex-1 self-center text-foreground whitespace-pre-wrap min-w-0 break-words">{reply.content}</p>
            </div>
            <div className="mt-1 flex items-center gap-3 text-xs">
                {canMention && mentionName && (
                    <button
                        type="button"
                        onClick={() => onMention(mentionName)}
                        className="text-muted-foreground hover:text-primary transition-colors"
                    >
                        {t('eventDetail.thread.reply.mention', 'Reply to this')}
                    </button>
                )}
                {canMention && !reply.isMine && (
                    <button
                        type="button"
                        onClick={onReport}
                        className="inline-flex items-center gap-1 text-muted-foreground hover:text-destructive transition-colors"
                        aria-label={t('eventDetail.thread.report.reply', 'Report reply')}
                    >
                        <Flag className="w-3 h-3" />
                        {t('eventDetail.thread.report.button', 'Report')}
                    </button>
                )}
                {reply.isMine &&
                    (confirmingDelete ? (
                        <span className="flex items-center gap-1.5">
                            <span className="text-muted-foreground">{t('eventDetail.thread.confirmDelete', 'Delete this?')}</span>
                            <Button type="button" variant="destructive" size="sm" className="h-6 px-2 text-xs" disabled={isDeleting} onClick={onDelete}>
                                {isDeleting && <Loader2 className="w-3 h-3 animate-spin" />}
                                {t('buttons.delete', 'Delete')}
                            </Button>
                            <Button type="button" variant="ghost" size="sm" className="h-6 px-2 text-xs" disabled={isDeleting} onClick={() => setConfirmingDelete(false)}>
                                {t('buttons.cancel', 'Cancel')}
                            </Button>
                        </span>
                    ) : (
                        <button
                            type="button"
                            onClick={() => setConfirmingDelete(true)}
                            className="inline-flex items-center gap-1 text-muted-foreground hover:text-destructive transition-colors"
                            aria-label={t('eventDetail.thread.reply.delete', 'Delete reply')}
                        >
                            <Trash2 className="w-3 h-3" />
                            {t('buttons.delete', 'Delete')}
                        </button>
                    ))}
            </div>
        </li>
    );
}
