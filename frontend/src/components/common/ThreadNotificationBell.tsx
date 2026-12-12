import { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { formatDistanceToNow, isValid, parseISO } from 'date-fns';
import { AtSign, CheckCheck, Flag, Loader2, MessageCircle } from 'lucide-react';
import { useAuth } from '../../context/AuthContext';
import { toast } from '../../store/useToastStore';
import { cn, getDateFnsLocale } from '../../lib/utils';
import { Button } from '../ui/button';
import { Badge } from '../ui/badge';
import { Popover, PopoverContent, PopoverTrigger } from '../ui/popover';
import { ScrollArea } from '../ui/scroll-area';
import {
    getListMyNotificationsQueryKey,
    useListMyNotifications,
    useMarkMyNotificationsRead,
} from '../../api/generated/user/user';
import { UserNotificationKind, type UserNotification } from '../../api/generated/model';
import { SHARED_EVENT_PARAM } from '../../hooks/useSharedEventDeepLink';
import UserAvatar from './UserAvatar';

const NOTIFICATION_PARAMS = { limit: 30 } as const;

export function ThreadNotificationBell() {
    const { t, i18n } = useTranslation();
    const { isAuthenticated } = useAuth();
    const navigate = useNavigate();
    const queryClient = useQueryClient();
    const [isOpen, setIsOpen] = useState(false);
    const locale = getDateFnsLocale(i18n.language);

    const { data, isLoading, isError, refetch } = useListMyNotifications(NOTIFICATION_PARAMS, {
        query: { enabled: isAuthenticated, staleTime: 60 * 1000, refetchOnWindowFocus: true },
    });

    const { mutate: markRead, isPending: isMarkingRead } = useMarkMyNotificationsRead({
        mutation: {
            onError: (err) => toast.apiError(err, t('notifications.markReadError', 'Failed to mark notifications as read.')),
            onSettled: () => queryClient.invalidateQueries({ queryKey: getListMyNotificationsQueryKey() }),
        },
    });

    if (!isAuthenticated) return null;

    const notifications = data?.notifications ?? [];
    const unreadCount = data?.unreadCount ?? 0;

    const handleMarkAllRead = () => {
        markRead({ data: data?.fetchedAt ? { readBefore: data.fetchedAt } : {} });
    };

    const handleSelect = (item: UserNotification) => {
        setIsOpen(false);
        navigate(`/?${new URLSearchParams({ [SHARED_EVENT_PARAM]: item.eventId }).toString()}`);
    };

    const describe = (item: UserNotification) => {
        const name = item.actor?.displayName || t('eventDetail.thread.unknownAuthor', 'Deleted user');
        switch (item.kind) {
            case UserNotificationKind.THREAD_REPLY:
                return t('threadNotifications.reply', { name, defaultValue: '{{name}} replied to your thread' });
            case UserNotificationKind.REPORT:
                return t('threadNotifications.report', { name, defaultValue: '{{name}} reported a post' });
            default:
                return t('threadNotifications.mention', { name, defaultValue: '{{name}} mentioned you' });
        }
    };

    return (
        <Popover
            open={isOpen}
            onOpenChange={(next) => {
                setIsOpen(next);
                if (next) void refetch();
            }}
        >
            <PopoverTrigger asChild>
                <Button
                    type="button"
                    variant="outline"
                    size="icon"
                    className="relative rounded-full w-9 h-9"
                    aria-label={t('threadNotifications.title', 'Replies & mentions')}
                    title={t('threadNotifications.title', 'Replies & mentions')}
                >
                    <MessageCircle className="w-4 h-4" />
                    {unreadCount > 0 && (
                        <span
                            data-testid="thread-notification-unread-badge"
                            className="absolute -top-1 -right-1 min-w-[18px] h-[18px] px-1 rounded-full bg-destructive text-destructive-foreground text-[10px] font-bold leading-none flex items-center justify-center shadow-sm ring-2 ring-background"
                        >
                            {unreadCount > 99 ? '99+' : unreadCount}
                        </span>
                    )}
                </Button>
            </PopoverTrigger>

            <PopoverContent
                align="end"
                className="w-[360px] max-w-[calc(100vw-2rem)] p-0 bg-popover text-popover-foreground border border-border shadow-xl rounded-2xl mt-2 overflow-hidden"
            >
                <div className="flex items-center justify-between gap-2 px-4 py-3 border-b border-border bg-muted/30">
                    <div className="flex items-center gap-2 min-w-0">
                        <MessageCircle className="w-4 h-4 text-primary shrink-0" />
                        <h3 className="text-sm font-bold text-foreground truncate">
                            {t('threadNotifications.title', 'Replies & mentions')}
                        </h3>
                        {unreadCount > 0 && (
                            <Badge variant="secondary" className="h-5 px-1.5 text-[11px] font-semibold shrink-0">
                                {unreadCount}
                            </Badge>
                        )}
                    </div>
                    {unreadCount > 0 && (
                        <Button
                            type="button"
                            variant="ghost"
                            size="sm"
                            disabled={isMarkingRead}
                            onClick={handleMarkAllRead}
                            className="h-7 px-2 text-xs text-muted-foreground hover:text-foreground shrink-0"
                        >
                            <CheckCheck className="w-3.5 h-3.5 mr-1" />
                            {t('notifications.markAllRead', 'Mark all read')}
                        </Button>
                    )}
                </div>

                {isLoading ? (
                    <div className="flex items-center justify-center py-10">
                        <Loader2 className="w-5 h-5 animate-spin text-primary" />
                    </div>
                ) : isError ? (
                    <div className="p-6 text-center space-y-2">
                        <p className="text-sm text-muted-foreground">{t('notifications.loadError', 'Failed to load notifications.')}</p>
                        <Button type="button" variant="outline" size="sm" onClick={() => void refetch()}>
                            {t('notifications.retry', 'Retry')}
                        </Button>
                    </div>
                ) : notifications.length === 0 ? (
                    <div className="p-8 text-center">
                        <MessageCircle className="w-7 h-7 mx-auto text-muted-foreground/40 mb-2" />
                        <p className="text-sm text-muted-foreground">
                            {t('threadNotifications.empty', 'No replies or mentions yet.')}
                        </p>
                    </div>
                ) : (
                    <ScrollArea className="max-h-[360px]">
                        <div className="divide-y divide-border/70 w-full min-w-0">
                            {notifications.map((item) => {
                                const created = parseISO(item.createdAt);
                                const createdLabel = isValid(created) ? formatDistanceToNow(created, { addSuffix: true, locale }) : '';
                                const Icon =
                                    item.kind === UserNotificationKind.MENTION ? AtSign : item.kind === UserNotificationKind.REPORT ? Flag : MessageCircle;
                                return (
                                    <button
                                        key={item.id}
                                        type="button"
                                        onClick={() => handleSelect(item)}
                                        className={cn(
                                            'w-full px-4 py-3 text-left hover:bg-muted/60 transition-colors focus:outline-none focus-visible:bg-muted/80',
                                            !item.isRead && 'bg-primary/5',
                                        )}
                                    >
                                        <div className="flex items-start gap-2.5 min-w-0">
                                            <span className="relative shrink-0">
                                                <UserAvatar name={item.actor?.displayName} imageUrl={item.actor?.profileImageUrl} isBot={item.actor?.isBot} className="w-8 h-8 text-xs" />
                                                <span className="absolute -bottom-1 -right-1 rounded-full bg-popover p-0.5">
                                                    <Icon className={cn('w-3 h-3', item.isRead ? 'text-muted-foreground' : 'text-primary')} />
                                                </span>
                                            </span>
                                            <div className="min-w-0 flex-1 space-y-0.5">
                                                <div className="flex items-start justify-between gap-2 min-w-0">
                                                    <p className="text-sm font-semibold text-foreground leading-snug min-w-0 break-words">
                                                        {describe(item)}
                                                    </p>
                                                    {createdLabel && (
                                                        <span className="text-[11px] text-muted-foreground whitespace-nowrap shrink-0 mt-0.5">
                                                            {createdLabel}
                                                        </span>
                                                    )}
                                                </div>
                                                <p className="text-xs text-muted-foreground line-clamp-2 break-words">{item.content}</p>
                                                <p className="text-[11px] text-primary truncate">{item.eventTitle}</p>
                                            </div>
                                        </div>
                                    </button>
                                );
                            })}
                        </div>
                    </ScrollArea>
                )}
            </PopoverContent>
        </Popover>
    );
}
