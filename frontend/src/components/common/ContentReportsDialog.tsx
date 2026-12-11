import { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { formatDistanceToNow, isValid, parseISO } from 'date-fns';
import { Flag, Loader2 } from 'lucide-react';
import { toast } from '../../store/useToastStore';
import { getDateFnsLocale } from '../../lib/utils';
import { Button } from '../ui/button';
import { ScrollArea } from '../ui/scroll-area';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '../ui/dialog';
import { getListMyNotificationsQueryKey, useDeleteUserProfileImage } from '../../api/generated/user/user';
import {
    getListContentReportsQueryKey,
    getListEventThreadRepliesQueryKey,
    getListEventThreadsQueryKey,
    useDeleteEventThread,
    useDeleteEventThreadReply,
    useDismissContentReport,
    useListContentReports,
} from '../../api/generated/threads/threads';
import { ContentReportStatus, ContentReportTargetKind, type ContentReport } from '../../api/generated/model';
import { SHARED_EVENT_PARAM } from '../../hooks/useSharedEventDeepLink';
import LevelBadge from './LevelBadge';
import UserAvatar from './UserAvatar';

const STATUSES = Object.values(ContentReportStatus);

interface ContentReportsDialogProps {
    open: boolean;
    onOpenChange: (open: boolean) => void;
}

/** 관리자 전용: 스레드·답글 신고 목록. 글 삭제(기존 삭제 API)나 기각으로 처리한다. */
export default function ContentReportsDialog({ open, onOpenChange }: ContentReportsDialogProps) {
    const { t, i18n } = useTranslation();
    const navigate = useNavigate();
    const queryClient = useQueryClient();
    const [status, setStatus] = useState<ContentReportStatus>(ContentReportStatus.OPEN);
    const locale = getDateFnsLocale(i18n.language);

    const { data, isLoading, isError, refetch } = useListContentReports({ status, limit: 50 }, { query: { enabled: open } });
    const reports = data?.reports ?? [];

    const onSettled = () => queryClient.invalidateQueries({ queryKey: getListContentReportsQueryKey() });
    const onError = (err: unknown) => toast.apiError(err, t('reports.actionFailed', 'Failed to process the report.'));
    const dismiss = useDismissContentReport({ mutation: { onError, onSettled } });
    const deleteThread = useDeleteEventThread({ mutation: { onError, onSettled } });
    const deleteReply = useDeleteEventThreadReply({ mutation: { onError, onSettled } });
    const removeAvatar = useDeleteUserProfileImage({ mutation: { onError, onSettled } });
    const busy = dismiss.isPending || deleteThread.isPending || deleteReply.isPending || removeAvatar.isPending;

    // 삭제된 글이 열려 있는 스레드·답글 목록과 알림 벨에서도 사라지게 한다
    const refreshAfterDelete = (r: ContentReport) => {
        if (r.eventId) void queryClient.invalidateQueries({ queryKey: getListEventThreadsQueryKey(r.eventId) });
        if (r.threadId) void queryClient.invalidateQueries({ queryKey: getListEventThreadRepliesQueryKey(r.threadId) });
        void queryClient.invalidateQueries({ queryKey: getListMyNotificationsQueryKey() });
    };

    const deletePost = (r: ContentReport) => {
        const options = { onSuccess: () => refreshAfterDelete(r) };
        if (r.targetKind === ContentReportTargetKind.REPLY && r.replyId) {
            deleteReply.mutate({ replyId: r.replyId }, options);
        } else if (r.targetKind === ContentReportTargetKind.THREAD && r.threadId) {
            deleteThread.mutate({ threadId: r.threadId }, options);
        }
    };

    const removeAuthorAvatar = (r: ContentReport) => {
        if (!r.targetAuthor) return;
        removeAvatar.mutate(
            { userId: r.targetAuthor.id },
            {
                onSuccess: () => {
                    refreshAfterDelete(r);
                    toast.success(t('reports.avatarRemoved', 'Profile photo removed.'));
                },
            },
        );
    };

    const openEvent = (eventId: string) => {
        onOpenChange(false);
        navigate(`/?${new URLSearchParams({ [SHARED_EVENT_PARAM]: eventId }).toString()}`);
    };

    return (
        <Dialog open={open} onOpenChange={onOpenChange}>
            <DialogContent className="sm:max-w-2xl bg-background text-foreground">
                <DialogHeader>
                    <DialogTitle className="flex items-center gap-2">
                        <Flag className="w-4 h-4 text-destructive" />
                        {t('reports.title', 'Reports')}
                    </DialogTitle>
                    <DialogDescription>
                        {t('reports.description', 'Delete the post or dismiss the report. Deleting a post settles every open report on it.')}
                    </DialogDescription>
                </DialogHeader>

                <div className="flex gap-1.5" role="tablist">
                    {STATUSES.map((s) => (
                        <Button
                            key={s}
                            type="button"
                            role="tab"
                            aria-selected={status === s}
                            variant={status === s ? 'default' : 'outline'}
                            size="sm"
                            className="h-7 px-3 text-xs"
                            onClick={() => setStatus(s)}
                        >
                            {t(`reports.status.${s}`)}
                        </Button>
                    ))}
                </div>

                {isLoading ? (
                    <div className="flex justify-center py-10">
                        <Loader2 className="w-5 h-5 animate-spin text-primary" />
                    </div>
                ) : isError ? (
                    <div className="py-6 text-center space-y-2">
                        <p className="text-sm text-muted-foreground">{t('reports.loadFailed', 'Failed to load reports.')}</p>
                        <Button type="button" variant="outline" size="sm" onClick={() => void refetch()}>
                            {t('notifications.retry', 'Retry')}
                        </Button>
                    </div>
                ) : reports.length === 0 ? (
                    <p className="py-10 text-center text-sm text-muted-foreground">{t('reports.empty', 'No reports.')}</p>
                ) : (
                    <ScrollArea className="max-h-[60vh] pr-2">
                        <ul className="space-y-2.5">
                            {reports.map((r) => {
                                const created = parseISO(r.createdAt);
                                const when = isValid(created) ? formatDistanceToNow(created, { addSuffix: true, locale }) : '';
                                const postGone = r.targetKind === ContentReportTargetKind.REPLY ? !r.replyId : !r.threadId;
                                return (
                                    <li key={r.id} className="rounded-xl border border-border/60 bg-card px-4 py-3 space-y-1.5 text-sm">
                                        <div className="flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted-foreground">
                                            <span className="rounded-full bg-destructive/10 px-2 py-0.5 font-semibold text-destructive">
                                                {t(`eventDetail.thread.report.reasons.${r.reason}`)}
                                            </span>
                                            <span>{t(`reports.target.${r.targetKind}`)}</span>
                                            <span>·</span>
                                            <span className="inline-flex items-center gap-1 min-w-0">
                                                {t('reports.reportedBy', 'Reported by')}
                                                <UserAvatar name={r.reporter?.displayName} imageUrl={r.reporter?.profileImageUrl} className="w-4 h-4 text-[9px]" />
                                                {r.reporter && <LevelBadge level={r.reporter.level} isAdmin={r.reporter.isAdmin} isBot={r.reporter.isBot} />}
                                                <span className="font-semibold text-foreground truncate">
                                                    {r.reporter?.displayName || t('eventDetail.thread.unknownAuthor', 'Deleted user')}
                                                </span>
                                            </span>
                                            {when && <span>· {when}</span>}
                                        </div>
                                        <div className="rounded-lg bg-muted/50 px-3 py-2">
                                            <p className="flex items-center gap-1.5 text-xs text-muted-foreground mb-0.5 min-w-0">
                                                <UserAvatar name={r.targetAuthor?.displayName} imageUrl={r.targetAuthor?.profileImageUrl} className="w-5 h-5 text-[10px]" />
                                                {r.targetAuthor?.displayName || t('eventDetail.thread.unknownAuthor', 'Deleted user')}
                                                {postGone && ` · ${t('reports.postGone', 'Post already deleted')}`}
                                            </p>
                                            <p className="whitespace-pre-wrap break-words">{r.targetContent}</p>
                                        </div>
                                        {r.note && (
                                            <p className="text-xs whitespace-pre-wrap break-words">
                                                <span className="text-muted-foreground">{t('reports.note', 'Note')}: </span>
                                                {r.note}
                                            </p>
                                        )}
                                        <div className="flex flex-wrap items-center gap-2 pt-0.5">
                                            {r.eventId && (
                                                <button
                                                    type="button"
                                                    onClick={() => openEvent(r.eventId!)}
                                                    className="text-xs text-primary hover:underline truncate max-w-[50%]"
                                                >
                                                    {r.eventTitle || t('reports.openEvent', 'Open event')}
                                                </button>
                                            )}
                                            <span className="flex-1" />
                                            {r.targetAuthor?.profileImageUrl && (
                                                <Button
                                                    type="button"
                                                    variant="outline"
                                                    size="sm"
                                                    className="h-7 px-2.5 text-xs"
                                                    disabled={busy}
                                                    onClick={() => removeAuthorAvatar(r)}
                                                >
                                                    {t('reports.removeAvatar', 'Remove profile photo')}
                                                </Button>
                                            )}
                                            {r.status === ContentReportStatus.OPEN && (
                                                <>
                                                    {!postGone && (
                                                        <Button type="button" variant="destructive" size="sm" className="h-7 px-2.5 text-xs" disabled={busy} onClick={() => deletePost(r)}>
                                                            {t('reports.deletePost', 'Delete post')}
                                                        </Button>
                                                    )}
                                                    <Button
                                                        type="button"
                                                        variant="outline"
                                                        size="sm"
                                                        className="h-7 px-2.5 text-xs"
                                                        disabled={busy}
                                                        onClick={() => dismiss.mutate({ reportId: r.id })}
                                                    >
                                                        {t('reports.dismiss', 'Dismiss')}
                                                    </Button>
                                                </>
                                            )}
                                        </div>
                                    </li>
                                );
                            })}
                        </ul>
                    </ScrollArea>
                )}
            </DialogContent>
        </Dialog>
    );
}
