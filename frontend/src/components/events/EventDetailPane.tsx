import { useState } from 'react';
import EventCategoryBadge from './EventCategoryBadge';
import { ArrowLeft, Calendar, Clock, MapPin, Users, Mic2, Edit2, Trash2, Bookmark, UserCheck, RotateCcw, Loader2, Star, Link2, CalendarPlus } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { useQueryClient } from '@tanstack/react-query';
import { useAuth } from '../../context/AuthContext';
import { useEventStore } from '../../store/useEventStore';
import { toast } from '../../store/useToastStore';
import { Button } from '../ui/button';
import { cn, formatEventPeriod, formatLocalizedDate, formatLocalizedTime, getSafeExternalUrl } from '../../lib/utils';
import EventThreadSection from './EventThreadSection';
import UltraOrangeSection from './UltraOrangeSection';
import { CreditVoteSection } from '../common/CreditVoteSection';
import { ModificationRequestsSection } from '../common/ModificationRequestsSection';
import { RelatedLinkBadge } from '../common/RelatedLinkBadge';
import { useGoogleCalendarSync } from '../../hooks/useGoogleCalendarSync';
import { buildEventShareText, buildEventShareUrl, buildXPostIntentUrl, getShareOrigin } from '../../lib/share';
import {
    useGetEventsEventId,
    usePutEventsEventIdAction,
    usePostEventsEventIdRate,
    useDeleteEventsEventIdRate,
    getGetEventsEventIdQueryKey,
    getGetEventsQueryKey,
} from '../../api/generated/events/events';
import {
    useGetUsersMeEvents,
    getGetUsersMeEventsQueryKey,
} from '../../api/generated/user/user';
import {
    PutEventsEventIdActionBodyStatus,
    UserEventActionStatus,
    type Event,
    type UserEventAction,
} from '../../api/generated/model';

interface EventActionMutationContext {
    previousActions?: UserEventAction[];
    previousEvent?: Event;
}

interface EventDetailPaneProps {
    onEdit?: () => void;
    onDelete?: () => void;
    isDeleting?: boolean;
    onArtistSelect?: (artist: { id: string; name: string }) => void;
    onVenueSelect?: (venue: { id: string; name: string; lat?: number; lng?: number }) => void;
}

export default function EventDetailPane({
    onEdit,
    onDelete,
    isDeleting = false,
    onArtistSelect,
    onVenueSelect,
}: EventDetailPaneProps) {
    const { t, i18n } = useTranslation();
    const queryClient = useQueryClient();
    const { isAuthenticated, user } = useAuth();
    const selectedEvent = useEventStore((state) => state.selectedEvent);
    const clearSelection = useEventStore((state) => state.clearSelection);
    const [hoverScore, setHoverScore] = useState<number | null>(null);
    const googleCalendar = useGoogleCalendarSync();

    const eventId = selectedEvent?.id || '';

    const { data: eventData, isLoading } = useGetEventsEventId(
        eventId,
        {
            query: {
                enabled: !!eventId,
            },
        }
    );

    const { data: myEventActions } = useGetUsersMeEvents({
        query: {
            enabled: isAuthenticated,
        },
    });

    const currentStatus: 0 | 1 | 2 = isAuthenticated
        ? (myEventActions?.find((a) => a.eventId === eventId)?.status ?? 0)
        : 0;

    const snapshotEventActionContext = async (targetEventId: string) => {
        const actionsKey = getGetUsersMeEventsQueryKey();
        const eventKey = getGetEventsEventIdQueryKey(targetEventId);

        await Promise.all([
            queryClient.cancelQueries({ queryKey: actionsKey }),
            queryClient.cancelQueries({ queryKey: eventKey }),
        ]);

        return {
            actionsKey,
            eventKey,
            previousActions: queryClient.getQueryData<UserEventAction[]>(actionsKey),
            previousEvent: queryClient.getQueryData<Event>(eventKey),
        };
    };

    const rollbackEventActionContext = (
        targetEventId: string,
        context?: EventActionMutationContext
    ) => {
        if (context?.previousActions !== undefined) {
            queryClient.setQueryData(getGetUsersMeEventsQueryKey(), context.previousActions);
        }
        if (context?.previousEvent !== undefined) {
            queryClient.setQueryData(
                getGetEventsEventIdQueryKey(targetEventId),
                context.previousEvent
            );
        }
    };

    const invalidateEventActionQueries = (targetEventId: string) => {
        queryClient.invalidateQueries({ queryKey: getGetUsersMeEventsQueryKey() });
        queryClient.invalidateQueries({ queryKey: getGetEventsEventIdQueryKey(targetEventId) });
        queryClient.invalidateQueries({ queryKey: getGetEventsQueryKey() });
    };

    const actionMutation = usePutEventsEventIdAction<unknown, EventActionMutationContext>({
        mutation: {
            onMutate: async ({ eventId: targetEventId, data }) => {
                const { actionsKey, eventKey, previousActions, previousEvent } =
                    await snapshotEventActionContext(targetEventId);

                const prevStatus =
                    previousActions?.find((a) => a.eventId === targetEventId)?.status ?? 0;
                const nextStatus = data.status;

                queryClient.setQueryData<UserEventAction[]>(actionsKey, (old = []) => {
                    const filtered = old.filter((a) => a.eventId !== targetEventId);
                    if (nextStatus === PutEventsEventIdActionBodyStatus.NUMBER_0) {
                        return filtered;
                    }
                    return [
                        ...filtered,
                        {
                            eventId: targetEventId,
                            status: nextStatus as UserEventActionStatus,
                        },
                    ];
                });

                if (previousEvent) {
                    let countDelta = 0;
                    if (prevStatus !== 2 && nextStatus === 2) countDelta = 1;
                    if (prevStatus === 2 && nextStatus !== 2) countDelta = -1;

                    const hadRating =
                        previousActions?.find((a) => a.eventId === targetEventId)?.rating ??
                        previousEvent.myRating;
                    const shouldRemoveRating =
                        prevStatus === 2 && nextStatus !== 2 && hadRating !== undefined && hadRating > 0;

                    const nextCount = Math.max(0, (previousEvent.attendeeCount ?? 0) + countDelta);
                    const nextRatingCount = shouldRemoveRating
                        ? Math.max(0, (previousEvent.ratingCount ?? 0) - 1)
                        : previousEvent.ratingCount;
                    const nextRatingSum = shouldRemoveRating
                        ? Math.max(0, (previousEvent.ratingSum ?? 0) - (hadRating ?? 0))
                        : previousEvent.ratingSum;

                    queryClient.setQueryData<Event>(eventKey, {
                        ...previousEvent,
                        attendeeCount: nextCount,
                        myRating: shouldRemoveRating ? undefined : previousEvent.myRating,
                        ratingCount: nextRatingCount,
                        ratingSum: nextRatingSum,
                    });
                }

                return { previousActions, previousEvent };
            },
            onError: (err, { eventId: targetEventId }, context) => {
                rollbackEventActionContext(targetEventId, context);
                toast.apiError(
                    err,
                    t('eventDetail.action.updateFailed', 'Failed to update event status.')
                );
            },
            onSettled: (_data, _error, { eventId: targetEventId }) => {
                invalidateEventActionQueries(targetEventId);
            },
        },
    });

    const rateMutation = usePostEventsEventIdRate<unknown, EventActionMutationContext>({
        mutation: {
            onMutate: async ({ eventId: targetEventId, data }) => {
                const { actionsKey, eventKey, previousActions, previousEvent } =
                    await snapshotEventActionContext(targetEventId);

                const prevScore =
                    previousActions?.find((a) => a.eventId === targetEventId)?.rating ??
                    previousEvent?.myRating;
                const newScore = data.score;

                queryClient.setQueryData<UserEventAction[]>(actionsKey, (old = []) => {
                    const found = old.some((a) => a.eventId === targetEventId);
                    if (!found) {
                        return [
                            ...old,
                            {
                                eventId: targetEventId,
                                status: 2 as UserEventActionStatus,
                                rating: newScore,
                            },
                        ];
                    }
                    return old.map((a) => {
                        if (a.eventId === targetEventId) {
                            return { ...a, rating: newScore };
                        }
                        return a;
                    });
                });

                if (previousEvent) {
                    const oldCount = previousEvent.ratingCount ?? 0;
                    const oldSum = previousEvent.ratingSum ?? 0;
                    let nextCount = oldCount;
                    let nextSum = oldSum;

                    if (prevScore !== undefined && prevScore > 0) {
                        nextSum = oldSum - prevScore + newScore;
                    } else {
                        nextCount = oldCount + 1;
                        nextSum = oldSum + newScore;
                    }

                    queryClient.setQueryData<Event>(eventKey, {
                        ...previousEvent,
                        myRating: newScore,
                        ratingCount: nextCount,
                        ratingSum: nextSum,
                    });
                }

                return { previousActions, previousEvent };
            },
            onError: (err, { eventId: targetEventId }, context) => {
                rollbackEventActionContext(targetEventId, context);
                toast.apiError(
                    err,
                    t('eventDetail.rating.failed', 'Failed to submit rating.')
                );
            },
            onSuccess: () => {
                toast.success(t('eventDetail.rating.success', 'Rating submitted successfully.'));
            },
            onSettled: (_data, _error, { eventId: targetEventId }) => {
                invalidateEventActionQueries(targetEventId);
            },
        },
    });

    const deleteRateMutation = useDeleteEventsEventIdRate<unknown, EventActionMutationContext>({
        mutation: {
            onMutate: async ({ eventId: targetEventId }) => {
                const { actionsKey, eventKey, previousActions, previousEvent } =
                    await snapshotEventActionContext(targetEventId);

                const prevScore =
                    previousActions?.find((a) => a.eventId === targetEventId)?.rating ??
                    previousEvent?.myRating;

                queryClient.setQueryData<UserEventAction[]>(actionsKey, (old = []) => {
                    return old.map((a) => {
                        if (a.eventId === targetEventId) {
                            const { rating: _, ...rest } = a;
                            return rest as UserEventAction;
                        }
                        return a;
                    });
                });

                if (previousEvent && prevScore) {
                    queryClient.setQueryData<Event>(eventKey, {
                        ...previousEvent,
                        myRating: undefined,
                        ratingCount: Math.max(0, (previousEvent.ratingCount ?? 0) - 1),
                        ratingSum: Math.max(0, (previousEvent.ratingSum ?? 0) - prevScore),
                    });
                }

                return { previousActions, previousEvent };
            },
            onError: (err, { eventId: targetEventId }, context) => {
                rollbackEventActionContext(targetEventId, context);
                toast.apiError(
                    err,
                    t('eventDetail.rating.deleteFailed', 'Failed to delete rating.')
                );
            },
            onSuccess: () => {
                toast.success(t('eventDetail.rating.deleted', 'Rating deleted.'));
            },
            onSettled: (_data, _error, { eventId: targetEventId }) => {
                invalidateEventActionQueries(targetEventId);
            },
        },
    });

    if (!selectedEvent) return null;

    const isAttending = currentStatus === 2;
    const isRatingPending = rateMutation.isPending || deleteRateMutation.isPending;

    const displayEvent = eventData || selectedEvent;
    const canDelete = Boolean(
        user?.role === 'ADMIN' ||
        (displayEvent.status === 'PENDING' && user?.id && displayEvent.authorId === user.id)
    );
    const canEdit = Boolean(
        isAuthenticated && user && (displayEvent.status === 'APPROVED' || canDelete)
    );

    const currentRating = isAuthenticated
        ? (myEventActions?.find((a) => a.eventId === eventId)?.rating ??
            ('myRating' in displayEvent ? displayEvent.myRating : undefined))
        : undefined;

    const activeScore = hoverScore ?? currentRating ?? 0;

    const handleRate = (score: number) => {
        if (!isAuthenticated) {
            toast.info(t('auth.loginRequired', 'Login is required'));
            return;
        }
        if (!isAttending) {
            toast.info(
                t('eventDetail.rating.attendeeOnly', 'Only attendees can rate this event.')
            );
            return;
        }
        if (!eventId || isRatingPending) return;

        rateMutation.mutate({
            eventId,
            data: { score },
        });
    };

    const handleDeleteRating = () => {
        if (!isAuthenticated) {
            toast.info(t('auth.loginRequired', 'Login is required'));
            return;
        }
        if (!eventId || isRatingPending) return;

        deleteRateMutation.mutate({ eventId });
    };

    const venueId =
        ('venue' in displayEvent && displayEvent.venue?.id) ||
        ('venueId' in displayEvent ? displayEvent.venueId : undefined);
    const venueName =
        ('venue' in displayEvent && displayEvent.venue?.officialName) ||
        ('venueName' in displayEvent ? displayEvent.venueName : undefined);
    const venueLat =
        ('venue' in displayEvent ? displayEvent.venue?.latitude : undefined) ??
        ('latitude' in displayEvent ? displayEvent.latitude : undefined);
    const venueLng =
        ('venue' in displayEvent ? displayEvent.venue?.longitude : undefined) ??
        ('longitude' in displayEvent ? displayEvent.longitude : undefined);

    const eventRatingCount = 'ratingCount' in displayEvent ? displayEvent.ratingCount : undefined;
    const eventRatingSum = 'ratingSum' in displayEvent ? displayEvent.ratingSum : undefined;
    const summaryRating = 'rating' in displayEvent ? displayEvent.rating : undefined;
    const averageScore =
        eventRatingCount && eventRatingCount > 0 && eventRatingSum !== undefined
            ? (eventRatingSum / eventRatingCount).toFixed(1)
            : summaryRating !== undefined && summaryRating > 0
                ? summaryRating.toFixed(1)
                : null;


    const period = formatEventPeriod(displayEvent, i18n.language, true);
    const formattedDate = period?.dateRange ?? formatLocalizedDate(displayEvent, i18n.language, true);
    const openingTimeFormatted = formatLocalizedTime(displayEvent.openingTime, i18n.language);
    const startTimeFormatted = formatLocalizedTime(displayEvent.startTime, i18n.language);
    const endTimeFormatted = formatLocalizedTime(displayEvent.endTime, i18n.language);
    const safeRelatedLinks =
        'relatedLinks' in displayEvent && Array.isArray(displayEvent.relatedLinks)
            ? displayEvent.relatedLinks
                .map((raw) => getSafeExternalUrl(raw))
                .filter((safe): safe is string => safe !== null)
            : [];

    const shareUrl = eventId ? buildEventShareUrl(getShareOrigin(), eventId) : '';

    const handleCopyLink = async () => {
        if (!shareUrl) return;
        try {
            await navigator.clipboard.writeText(shareUrl);
            toast.success(t('eventDetail.share.copySuccess', 'Link copied.'));
        } catch {
            toast.error(t('eventDetail.share.copyFail', 'Failed to copy the link.'));
        }
    };

    const handleShareToX = () => {
        if (!shareUrl) return;
        const artistNames =
            'artists' in displayEvent && displayEvent.artists
                ? displayEvent.artists
                    .map((a) => a.officialName)
                    .filter((name): name is string => Boolean(name))
                : [];
        const text = buildEventShareText({
            title: displayEvent.title || '',
            dateTime: (period ? formattedDate : [formattedDate, startTimeFormatted].filter(Boolean).join(' ')) || null,
            venueName,
            artistNames,
        });
        window.open(buildXPostIntentUrl(text, shareUrl), '_blank', 'noopener,noreferrer');
    };

    const venueAddress = 'venue' in displayEvent ? displayEvent.venue?.address : undefined;

    const handleAddToCalendar = (saved?: Promise<boolean>) => {
        if (!eventId) return;
        googleCalendar.addEvent(
            { ...displayEvent, id: eventId },
            { venueName: venueName || undefined, address: venueAddress || undefined, url: shareUrl },
            saved
        );
    };

    const handleSetStatus = (nextStatus: PutEventsEventIdActionBodyStatus) => {
        if (!isAuthenticated) {
            toast.info(t('auth.loginRequired', 'Login is required'));
            return;
        }
        if (!eventId || actionMutation.isPending) return;

        const saved = actionMutation
            .mutateAsync({ eventId, data: { status: nextStatus } })
            .then(() => true, () => false);

        if (!googleCalendar.isAutoSyncEnabled) return;
        if (nextStatus === 2) handleAddToCalendar(saved);
        else if (currentStatus === 2) googleCalendar.removeEvent(eventId, saved);
    };

    return (
        <div className="w-full flex-1 min-h-0 flex flex-col animate-in fade-in slide-in-from-left-4 duration-300 overflow-hidden">
            {/* Header (좌측 상단 뒤로가기 버튼) */}
            <div className="flex items-center gap-2 px-3.5 py-2 border-b border-border/50 shrink-0">
                <Button
                    variant="ghost"
                    size="icon"
                    onClick={clearSelection}
                    className="rounded-full w-9 h-9 md:w-7 md:h-7 hover:bg-muted shrink-0"
                    title={t('buttons.back', 'Back')}
                    aria-label={t('buttons.back', 'Back')}
                >
                    <ArrowLeft className="w-4 h-4 text-foreground" />
                </Button>
                <h2 className="text-sm font-bold text-foreground truncate flex-1 min-w-0">
                    {t('eventDetail.title', 'Event Details')}
                </h2>
                {canEdit && onEdit && (
                    <Button
                        variant="ghost"
                        size="icon"
                        onClick={onEdit}
                        disabled={isDeleting}
                        className="rounded-full w-9 h-9 md:w-7 md:h-7 hover:bg-muted text-muted-foreground hover:text-primary shrink-0"
                        title={t('buttons.edit', 'Edit')}
                        aria-label={t('buttons.edit', 'Edit')}
                    >
                        <Edit2 className="w-3.5 h-3.5" />
                    </Button>
                )}
                {canDelete && onDelete && (
                    <Button
                        variant="ghost"
                        size="icon"
                        onClick={onDelete}
                        disabled={isDeleting}
                        className="rounded-full w-9 h-9 md:w-7 md:h-7 hover:bg-destructive/10 text-muted-foreground hover:text-destructive shrink-0"
                        title={t('buttons.delete', 'Delete')}
                        aria-label={t('buttons.delete', 'Delete')}
                    >
                        {isDeleting ? (
                            <Loader2 className="w-3.5 h-3.5 animate-spin" />
                        ) : (
                            <Trash2 className="w-3.5 h-3.5" />
                        )}
                    </Button>
                )}
            </div>

            {/* Content Scrollable Area */}
            <div className="flex-1 min-h-0 overflow-y-auto p-4 space-y-4">

                {/* Title & Metadata */}
                <div>
                    <EventCategoryBadge category={displayEvent.category} className="mb-1" />
                    <h1 className="text-lg font-bold tracking-tight text-primary mb-2 line-clamp-2 break-words">
                        {safeRelatedLinks.length > 0 ? (
                            <a
                                href={safeRelatedLinks[0]}
                                target="_blank"
                                rel="noopener noreferrer"
                                title={safeRelatedLinks[0]}
                                className="hover:underline underline-offset-2"
                            >
                                {displayEvent.title || 'Untitled Event'}
                            </a>
                        ) : (
                            displayEvent.title || 'Untitled Event'
                        )}
                    </h1>

                    <div className="space-y-1.5 text-xs text-muted-foreground">
                        <div className="flex items-start gap-2 min-w-0">
                            <Calendar className="w-4 h-4 text-primary shrink-0 mt-0.5" />
                            <span className="truncate min-w-0">{formattedDate || t('eventDetail.dateUnknown', 'Date TBD')}</span>
                        </div>
                        <div className="flex items-start gap-2 min-w-0">
                            <Clock className="w-4 h-4 text-primary shrink-0 mt-0.5" />
                            <div className="flex flex-wrap items-center gap-x-2 gap-y-1 text-foreground min-w-0">
                                {!period && (
                                    <>
                                        <span>
                                            <span className="text-[10px] font-semibold uppercase tracking-wider opacity-70 border border-border rounded px-1 mr-1">
                                                {t('eventList.timePrefix.door')}
                                            </span>
                                            {openingTimeFormatted || '-'}
                                        </span>
                                        <span className="text-border">|</span>
                                    </>
                                )}
                                <span>
                                    <span className="text-[10px] font-semibold uppercase tracking-wider opacity-70 border border-border rounded px-1 mr-1">
                                        {period ? t('eventList.timePrefix.open') : t('eventList.timePrefix.start')}
                                    </span>
                                    {startTimeFormatted || '-'}
                                </span>
                                <span className="text-border">|</span>
                                <span>
                                    <span className="text-[10px] font-semibold uppercase tracking-wider opacity-70 border border-border rounded px-1 mr-1">
                                        {period ? t('eventList.timePrefix.close') : t('eventList.timePrefix.end')}
                                    </span>
                                    {endTimeFormatted || '-'}
                                </span>
                            </div>
                        </div>
                        <div className="flex items-start gap-2 min-w-0">
                            <MapPin className="w-4 h-4 text-primary shrink-0 mt-0.5" />
                            {isLoading && !venueName ? (
                                <span className="truncate min-w-0">{t('eventDetail.loading', 'Loading...')}</span>
                            ) : venueId && venueName && onVenueSelect ? (
                                <button
                                    type="button"
                                    onClick={() =>
                                        onVenueSelect({
                                            id: venueId,
                                            name: venueName,
                                            lat: venueLat,
                                            lng: venueLng,
                                        })
                                    }
                                    className="text-left text-foreground hover:text-primary hover:underline underline-offset-2 transition-colors font-medium min-w-0 break-words cursor-pointer"
                                    title={t('eventDetail.searchByVenue', 'Search by this venue (from today)')}
                                >
                                    {venueName}
                                </button>
                            ) : (
                                <span className="truncate min-w-0">
                                    {venueName || t('eventDetail.venueUnknown', 'Venue TBD')}
                                </span>
                            )}
                        </div>
                        {typeof displayEvent.attendeeCount === 'number' && (
                            <div className="flex items-center gap-2">
                                <Users className="w-4 h-4 text-primary shrink-0" />
                                <span>{displayEvent.attendeeCount}</span>
                            </div>
                        )}
                        {averageScore !== null && (
                            <div className="flex items-center gap-2">
                                <Star className="w-4 h-4 fill-amber-400 text-amber-400 shrink-0" />
                                <span className="font-semibold text-foreground">
                                    {averageScore}
                                </span>
                                {typeof eventRatingCount === 'number' && eventRatingCount > 0 && (
                                    <span className="text-xs text-muted-foreground">
                                        ({eventRatingCount})
                                    </span>
                                )}
                            </div>
                        )}
                        {('artists' in displayEvent) && displayEvent.artists && displayEvent.artists.length > 0 && (
                            <div className="flex items-start gap-2 min-w-0">
                                <Mic2 className="w-4 h-4 text-primary shrink-0 mt-0.5" />
                                <div className="flex flex-wrap items-center gap-x-1.5 gap-y-1 min-w-0 flex-1">
                                    {displayEvent.artists
                                        .filter((a) => Boolean(a.officialName))
                                        .map((a, idx, arr) => {
                                            const label = a.disambiguation
                                                ? `${a.officialName} (${a.disambiguation})`
                                                : a.officialName!;
                                            return (
                                                <span key={a.id || idx} className="inline-flex items-center max-w-full min-w-0">
                                                    {a.id && onArtistSelect ? (
                                                        <button
                                                            type="button"
                                                            onClick={() =>
                                                                onArtistSelect({
                                                                    id: a.id!,
                                                                    name: a.officialName!,
                                                                })
                                                            }
                                                            className="text-left text-foreground hover:text-primary hover:underline underline-offset-2 transition-colors font-medium min-w-0 break-words cursor-pointer"
                                                            title={t('eventDetail.searchByArtist', 'Search by this performer (from today)')}
                                                        >
                                                            {label}
                                                        </button>
                                                    ) : (
                                                        <span className="text-foreground min-w-0 break-words">{label}</span>
                                                    )}
                                                    {idx < arr.length - 1 && (
                                                        <span className="text-muted-foreground shrink-0">,</span>
                                                    )}
                                                </span>
                                            );
                                        })}
                                </div>
                            </div>
                        )}
                        {safeRelatedLinks.length > 0 && (
                            <div className="flex flex-wrap items-center gap-1.5 mt-2">
                                {safeRelatedLinks.map((linkUrl, idx) => (
                                    <RelatedLinkBadge key={`${linkUrl}-${idx}`} url={linkUrl} />
                                ))}
                            </div>
                        )}
                    </div>

                    {/* 공유: 링크 복사 / X Web Intent */}
                    {eventId && (
                        <div className="mt-2.5 flex items-center gap-1.5">
                            <Button
                                type="button"
                                variant="outline"
                                size="sm"
                                onClick={handleCopyLink}
                                className="h-8 flex-1 text-xs gap-1.5"
                            >
                                <Link2 className="w-3.5 h-3.5" />
                                {t('eventDetail.share.copyLink', 'Copy link')}
                            </Button>
                            <Button
                                type="button"
                                variant="outline"
                                size="sm"
                                onClick={handleShareToX}
                                className="h-8 flex-1 text-xs gap-1.5"
                            >
                                <svg viewBox="0 0 24 24" aria-hidden="true" className="w-3 h-3 fill-current">
                                    <path d="M18.244 2.25h3.308l-7.227 8.26 8.502 11.24H16.17l-5.214-6.817L4.99 21.75H1.68l7.73-8.835L1.254 2.25H8.08l4.713 6.231zm-1.161 17.52h1.833L7.084 4.126H5.117z" />
                                </svg>
                                {t('eventDetail.share.shareToX', 'Share on X')}
                            </Button>
                        </div>
                    )}

                    {/* 울트라 오렌지 꺾기: 이벤트 응원 (지도 아이콘 광채 + 상시·우선 표시) */}
                    {eventId && (
                        <div className="mt-2.5">
                            <UltraOrangeSection
                                eventId={eventId}
                                activeCount={displayEvent.ultraOrangeCount ?? 0}
                                expiresAt={displayEvent.ultraOrangeExpiresAt}
                                isApproved={displayEvent.status === 'APPROVED'}
                                // 종료 시각 미지정 이벤트는 서버와 같이 개최일 23:59:59(UTC+9)를 종료로 본다
                                eventEndsAt={
                                    displayEvent.endTime ??
                                    ((displayEvent.endDate ?? displayEvent.date)
                                        ? `${displayEvent.endDate ?? displayEvent.date}T23:59:59+09:00`
                                        : undefined)
                                }
                            />
                        </div>
                    )}

                    {/* 공인 데이터 수정 리퀘스트 (기본 접힘) */}
                    {eventId && displayEvent.status === 'APPROVED' && (
                        <div className="mt-2.5">
                            <ModificationRequestsSection
                                entityType="EVENT"
                                entityId={eventId}
                                initialValues={{ title: displayEvent.title }}
                                isPeriodEvent={displayEvent.eventType === 'PERIOD'}
                                onProposeEdit={canEdit && onEdit ? onEdit : undefined}
                            />
                        </div>
                    )}

                    {/* 체크·참가 버튼. 참가를 풀면 평점도 삭제되므로 참가 중에는 해제만 노출 */}
                    <div className="mt-2.5 pt-2.5 border-t border-border/50 flex flex-col gap-1.5">
                        {currentStatus !== 0 && (
                            <div className="flex items-center justify-between text-xs">
                                <span
                                    className={
                                        currentStatus === 1
                                            ? 'inline-flex items-center gap-1 font-semibold text-amber-600 dark:text-amber-400 bg-amber-500/10 px-2 py-0.5 rounded-full text-[11px]'
                                            : 'inline-flex items-center gap-1 font-semibold text-emerald-600 dark:text-emerald-400 bg-emerald-500/10 px-2 py-0.5 rounded-full text-[11px]'
                                    }
                                >
                                    {currentStatus === 1 ? (
                                        <>
                                            <Bookmark className="w-2.5 h-2.5 fill-current" />
                                            {t('eventDetail.action.statusChecked', 'Checked')}
                                        </>
                                    ) : (
                                        <>
                                            <UserCheck className="w-2.5 h-2.5" />
                                            {t('eventDetail.action.statusAttending', 'Attending')}
                                        </>
                                    )}
                                </span>
                                {currentStatus === 2 && googleCalendar.isAvailable && (
                                    <Button
                                        type="button"
                                        variant="ghost"
                                        size="sm"
                                        onClick={() => handleAddToCalendar()}
                                        className="h-6 px-2 text-[11px] gap-1 text-muted-foreground hover:text-foreground"
                                    >
                                        <CalendarPlus className="w-3 h-3" />
                                        {t('googleCalendar.add', 'Add to Google Calendar')}
                                    </Button>
                                )}
                            </div>
                        )}
                        <div className="flex items-center gap-1.5">
                            <Button
                                type="button"
                                size="sm"
                                variant="outline"
                                disabled={actionMutation.isPending}
                                onClick={() => handleSetStatus(currentStatus === 0 ? 1 : 0)}
                                className={cn(
                                    'h-8 flex-1 text-xs font-semibold transition-all',
                                    currentStatus !== 0 &&
                                        'border-border text-muted-foreground hover:text-destructive hover:border-destructive/50 hover:bg-destructive/5'
                                )}
                            >
                                {currentStatus === 0 ? (
                                    <Bookmark className="w-3.5 h-3.5 mr-1.5" />
                                ) : (
                                    <RotateCcw className="w-3.5 h-3.5 mr-1.5" />
                                )}
                                {currentStatus === 0
                                    ? t('eventDetail.action.check', 'Check')
                                    : t('eventDetail.action.release', 'Release')}
                            </Button>
                            {!isAttending && (
                                <Button
                                    type="button"
                                    size="sm"
                                    disabled={actionMutation.isPending}
                                    onClick={() => handleSetStatus(2)}
                                    className="h-8 flex-1 text-xs font-semibold shadow-sm transition-all"
                                >
                                    <UserCheck className="w-3.5 h-3.5 mr-1.5" />
                                    {t('eventDetail.action.attend', 'Attend')}
                                </Button>
                            )}
                        </div>
                    </div>

                    {/* Rating Section (평점 등록 영역 — 참가중일 때만 노출) */}
                    {isAttending && (
                        <div className="mt-2 px-2.5 py-1.5 bg-muted/40 rounded-lg border border-border/50 flex flex-wrap items-center justify-between gap-2 animate-in fade-in slide-in-from-top-1 duration-200">
                            <div className="flex items-center gap-2">
                                <span className="text-[11px] font-bold text-foreground flex items-center gap-1 shrink-0">
                                    <Star className="w-3 h-3 fill-amber-400 text-amber-400" />
                                    {t('eventDetail.rating.title', 'Rating')}
                                </span>
                                <div className="flex items-center gap-0.5">
                                    {[1, 2, 3, 4, 5].map((star) => {
                                        const isFilled = star <= activeScore;
                                        return (
                                            <button
                                                key={star}
                                                type="button"
                                                disabled={isRatingPending}
                                                onClick={() => handleRate(star)}
                                                onMouseEnter={() => setHoverScore(star)}
                                                onMouseLeave={() => setHoverScore(null)}
                                                className="p-0.5 rounded transition-transform focus:outline-none focus-visible:ring-1 focus-visible:ring-primary cursor-pointer hover:scale-125 duration-150"
                                                title={t('eventDetail.rating.score', { score: star, defaultValue: '{{score}} stars' })}
                                                aria-label={`${star} stars`}
                                            >
                                                <Star
                                                    className={cn(
                                                        "w-4 h-4 transition-colors",
                                                        isFilled
                                                            ? "fill-amber-400 text-amber-400 drop-shadow-sm"
                                                            : "text-muted-foreground/30 hover:text-muted-foreground/60"
                                                    )}
                                                />
                                            </button>
                                        );
                                    })}
                                </div>
                                {isRatingPending && (
                                    <Loader2 className="w-3.5 h-3.5 animate-spin text-muted-foreground shrink-0" />
                                )}
                            </div>

                            {currentRating !== undefined && (
                                <button
                                    type="button"
                                    disabled={isRatingPending}
                                    onClick={handleDeleteRating}
                                    className="text-[10px] text-muted-foreground hover:text-destructive underline underline-offset-2 transition-colors cursor-pointer shrink-0"
                                >
                                    {t('eventDetail.rating.delete', 'Delete Rating')}
                                </button>
                            )}
                        </div>
                    )}
                </div>

                {/* Credit Section */}
                {eventId && (
                    <CreditVoteSection
                        entityType="EVENT"
                        entityId={eventId}
                        status={displayEvent.status}
                        authorId={displayEvent.authorId}
                        creditScore={displayEvent.creditScore}
                        creditCount={displayEvent.creditCount}
                        myCreditScore={displayEvent.myCreditScore}
                        highCreditSince={displayEvent.highCreditSince}
                        lowCreditSince={displayEvent.lowCreditSince}
                    />
                )}

                {/* Thread (커뮤니티) Section — 추천순 정렬 */}
                {eventId && <EventThreadSection eventId={eventId} />}
            </div>
        </div>
    );
}
