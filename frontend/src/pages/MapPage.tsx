import { useState, type CSSProperties, type ReactNode, type RefObject } from 'react';
import { useTranslation } from 'react-i18next';
import { useSearchParams } from 'react-router-dom';
import { useQueryClient } from '@tanstack/react-query';
import { format, parseISO, isValid } from 'date-fns';
import { Bookmark, Heart, Info, List, Map as MapIcon, Plus, Sparkles, UserCheck, X } from 'lucide-react';
import { useAuth } from '../context/AuthContext';
import { useEventStore } from '../store/useEventStore';
import { toast } from '../store/useToastStore';
import { cn } from '../lib/utils';
import { compareEventPriority } from '../lib/ultraOrange';
import { parseCategoryParam, serializeCategoryParam } from '../lib/eventCategory';
import { useViewportSupersetSync } from '../hooks/useViewportSupersetSync';
import { useResizableSidebarWidth } from '../hooks/useResizableSidebarWidth';
import { useSanitizePersonalFilterParams } from '../hooks/useSanitizePersonalFilterParams';
import { SHARED_EVENT_PARAM, useSharedEventDeepLink } from '../hooks/useSharedEventDeepLink';
import {
    useGetEvents,
    useDeleteEventsEventId,
    getGetEventsQueryKey,
    getGetEventsEventIdQueryKey,
} from '../api/generated/events/events';
import {
    getGetUsersMeEventsQueryKey,
    getGetUsersMeFollowingArtistsEventsQueryKey,
} from '../api/generated/user/user';
import { useGetArtistsArtistId } from '../api/generated/artists/artists';
import { useGetVenuesVenueId } from '../api/generated/venues/venues';
import { GetEventsMyAction, type EventCategory, type EventSummary } from '../api/generated/model';
import { Button } from '../components/ui/button';
import DatePicker from '../components/common/DatePicker';
import ArtistSearch from '../components/events/ArtistSearch';
import CategoryFilter from '../components/events/CategoryFilter';
import { ArtistInfoCard, FollowingArtistsInfoCard, VenueInfoCard } from '../components/events/EntityInfoCard';
import EventList from '../components/events/EventList';
import PersonalFilterTabs from '../components/events/PersonalFilterTabs';
import EventMap from '../components/map/EventMap';
import EventFormPane from '../components/events/EventFormPane';
import EventDetailPane from '../components/events/EventDetailPane';
import ContactLinks from '../components/common/ContactLinks';

// 백엔드 MaxEntityEventLimit과 동일 (출연자/공연장 검색은 시작 시각순 상위 200건)
const ENTITY_SEARCH_LIMIT = 200;

function isValidIsoTimestamp(raw: string | null): raw is string {
    if (!raw || raw.length > 64) return false;
    return isValid(parseISO(raw));
}

interface MapSidebarProps {
    isAuthenticated: boolean;
    personalFilterKey: string;
    selectionSeq: number;
    dismissSeq: number;
    selectedEvent: EventSummary | null;
    isHiddenOnMobile: boolean;
    containerRef: RefObject<HTMLDivElement>;
    desktopWidth: number | null;
    startDate: string | undefined;
    today: string;
    isDeleting: boolean;
    onClearSelection: () => void;
    onEventCreated: (info: { date: string; lat?: number; lng?: number }) => void;
    onDeleteEvent: (eventId: string) => void;
    onSearchByArtist: (artist: { id: string; name: string }) => void;
    onSearchByVenue: (venue: { id: string; name: string; lat?: number; lng?: number }) => void;
    renderDefaultContent: (handlers: {
        onOpenForm: () => void;
        onEditEvent: (event: EventSummary) => void;
    }) => ReactNode;
}

/**
 * 좌측 사이드바 폼 열림/편집 상태 컨트롤러.
 * 외부 스토어(useSyncExternalStore) 훅을 호출하지 않는 순수 상태 컴포넌트로 분리하여
 * 필터/선택/로그아웃 전환 시 폼 상태를 영구 초기화한다.
 */
function MapSidebar({
    isAuthenticated,
    personalFilterKey,
    selectionSeq,
    dismissSeq,
    selectedEvent,
    isHiddenOnMobile,
    containerRef,
    desktopWidth,
    startDate,
    today,
    isDeleting,
    onClearSelection,
    onEventCreated,
    onDeleteEvent,
    onSearchByArtist,
    onSearchByVenue,
    renderDefaultContent,
}: MapSidebarProps) {
    const [isFormOpen, setIsFormOpen] = useState(false);
    const [editingEvent, setEditingEvent] = useState<EventSummary | null>(null);
    const [prevPersonalFilterKey, setPrevPersonalFilterKey] = useState(personalFilterKey);
    const [prevSelectionSeq, setPrevSelectionSeq] = useState(selectionSeq);
    const [prevDismissSeq, setPrevDismissSeq] = useState(dismissSeq);

    const filterChanged = personalFilterKey !== prevPersonalFilterKey;
    const selectionChanged = selectionSeq !== prevSelectionSeq;
    const dismissChanged = dismissSeq !== prevDismissSeq;

    if (filterChanged) {
        setPrevPersonalFilterKey(personalFilterKey);
    }
    if (selectionChanged) {
        setPrevSelectionSeq(selectionSeq);
    }
    if (dismissChanged) {
        setPrevDismissSeq(dismissSeq);
    }
    if (
        (!isAuthenticated || filterChanged || selectionChanged || dismissChanged) &&
        (isFormOpen || editingEvent !== null)
    ) {
        setIsFormOpen(false);
        setEditingEvent(null);
    }

    const handleOpenForm = () => {
        if (!isAuthenticated) return;
        onClearSelection();
        setEditingEvent(null);
        setIsFormOpen(true);
    };

    const handleEditEvent = (event: EventSummary) => {
        if (!isAuthenticated) return;
        onClearSelection();
        setEditingEvent(event);
        setIsFormOpen(true);
    };

    const handleCloseForm = () => {
        setIsFormOpen(false);
        setEditingEvent(null);
    };

    return (
        <div
            ref={containerRef}
            style={desktopWidth === null ? undefined : ({ '--sidebar-width': `${desktopWidth}px` } as CSSProperties)}
            className={cn(
                // md 이상: 사용자가 조절한 너비(없으면 20%)를 280px ~ 컨테이너 60% 범위로 제한한다.
                'w-full flex flex-col shrink-0 md:w-[clamp(280px,var(--sidebar-width,20%),60%)] md:min-h-0',
                // 모바일: 지도 위를 덮는 패널. display:none 대신 invisible로 스크롤 위치와 폼 상태를 유지한다.
                'max-md:absolute max-md:inset-0 max-md:z-10 max-md:bg-background max-md:pt-2',
                isHiddenOnMobile && 'max-md:invisible'
            )}
        >
            {isAuthenticated && <PersonalFilterTabs />}
            <aside
                className={cn(
                    'flex-1 min-h-0 flex flex-col bg-card/50 backdrop-blur-sm border border-border rounded-xl shadow-md transition-all duration-500 overflow-x-hidden overflow-y-auto',
                    'max-md:bg-background max-md:border-x-0 max-md:border-b-0 max-md:rounded-none max-md:shadow-none max-md:transition-none'
                )}
            >
                {isFormOpen ? (
                    <EventFormPane
                        key={editingEvent?.id ?? 'new'}
                        editingEvent={editingEvent}
                        initialDate={startDate ?? today}
                        onCreated={onEventCreated}
                        onDelete={
                            isAuthenticated && editingEvent?.id
                                ? () => onDeleteEvent(editingEvent.id!)
                                : undefined
                        }
                        isDeleting={isDeleting}
                        onClose={handleCloseForm}
                    />
                ) : selectedEvent ? (
                    <EventDetailPane
                        onEdit={isAuthenticated ? () => handleEditEvent(selectedEvent) : undefined}
                        onDelete={
                            isAuthenticated && selectedEvent?.id
                                ? () => onDeleteEvent(selectedEvent.id!)
                                : undefined
                        }
                        isDeleting={isDeleting}
                        onArtistSelect={onSearchByArtist}
                        onVenueSelect={onSearchByVenue}
                    />
                ) : (
                    renderDefaultContent({
                        onOpenForm: handleOpenForm,
                        onEditEvent: handleEditEvent,
                    })
                )}
            </aside>
        </div>
    );
}

export default function MapPage() {
    const { t } = useTranslation();
    const queryClient = useQueryClient();
    const [searchParams, setSearchParams] = useSearchParams();
    const { isAuthenticated, isLoading: isAuthLoading } = useAuth();

    const today = format(new Date(), 'yyyy-MM-dd');
    const rawMyAction = searchParams.get('myAction');
    const myAction: GetEventsMyAction | undefined =
        rawMyAction === GetEventsMyAction.bookmarked || rawMyAction === GetEventsMyAction.attending
            ? rawMyAction
            : undefined;
    const rawFollowingArtists = searchParams.get('followingArtists');
    const isFollowingArtistsParam = rawFollowingArtists === 'true';
    const rawNewEventsSince = searchParams.get('newEventsSince');
    const validNewEventsSince = isValidIsoTimestamp(rawNewEventsSince) ? rawNewEventsSince : undefined;

    const followingArtistsEnabled = isFollowingArtistsParam && isAuthenticated;
    const newEventsSince = followingArtistsEnabled ? validNewEventsSince : undefined;
    const newEventsSinceEnabled = Boolean(newEventsSince);
    const myActionEnabled = !followingArtistsEnabled && Boolean(myAction) && isAuthenticated;
    const isPersonalFilterMode = followingArtistsEnabled || myActionEnabled;

    const artistId = isPersonalFilterMode ? undefined : (searchParams.get('artistId') || undefined);
    const artistName = isPersonalFilterMode ? undefined : (searchParams.get('artistName') || undefined);
    const venueId = isPersonalFilterMode ? undefined : (searchParams.get('venueId') || undefined);
    const venueName = isPersonalFilterMode ? undefined : (searchParams.get('venueName') || undefined);
    const isFilteredByEntity = Boolean(artistId || venueId);
    const categories = parseCategoryParam(searchParams.get('category'));
    const shouldBypassBounds = isFilteredByEntity || isPersonalFilterMode;

    const rawStart = searchParams.get('start');
    const rawEnd = searchParams.get('end');
    const startDate = newEventsSinceEnabled
        ? (rawStart || undefined)
        : followingArtistsEnabled
            ? (rawStart || today)
            : myActionEnabled
                ? (rawStart || undefined)
                : (rawStart ?? today);
    const isOpenEndedDateMode = isPersonalFilterMode || isFilteredByEntity;
    const endDate = isOpenEndedDateMode ? (rawEnd || undefined) : (rawEnd ?? today);

    const [dismissSeq, setDismissSeq] = useState(0);
    const { width: sidebarWidth, sidebarRef, handleProps: sidebarResizeHandleProps } = useResizableSidebarWidth();
    const [mobileView, setMobileView] = useState<'map' | 'panel'>(() =>
        searchParams.has(SHARED_EVENT_PARAM) ? 'panel' : 'map'
    );
    const mapFocusSeq = useEventStore((state) => state.mapFocusSeq);
    const [prevMapFocusSeq, setPrevMapFocusSeq] = useState(mapFocusSeq);
    if (mapFocusSeq !== prevMapFocusSeq) {
        setPrevMapFocusSeq(mapFocusSeq);
        setMobileView('map');
    }

    const mapBounds = useEventStore((state) => state.mapBounds);
    const viewportBounds = useEventStore((state) => state.viewportBounds);
    const queryLimit = useEventStore((state) => state.queryLimit);
    const syncViewportFilterKey = useEventStore((state) => state.syncViewportFilterKey);
    const recordViewportQueryOutcome = useEventStore((state) => state.recordViewportQueryOutcome);
    const clearViewportSuperset = useEventStore((state) => state.clearViewportSuperset);
    const setMapCenterTarget = useEventStore((state) => state.setMapCenterTarget);
    const clearSelection = useEventStore((state) => state.clearSelection);
    const selectedEvent = useEventStore((state) => state.selectedEvent);
    const selectionSeq = useEventStore((state) => state.selectionSeq);

    const viewportFilterKey = `${startDate ?? ''}|${endDate ?? ''}|${categories.join(',')}`;

    // 비로그인, 잘못된 값 또는 상호 충돌하는 개인화 필터 쿼리 파라미터 정리
    useSanitizePersonalFilterParams({
        rawMyAction,
        myAction,
        rawFollowingArtists,
        isFollowingArtistsParam,
        rawNewEventsSince,
        validNewEventsSince,
        isAuthLoading,
        isAuthenticated,
        searchParams,
        setSearchParams,
    });

    useSharedEventDeepLink(searchParams, setSearchParams);

    const personalFilterKey = isPersonalFilterMode
        ? `${myAction ?? ''}|${followingArtistsEnabled}|${newEventsSince ?? ''}`
        : '';

    // 지도 Bounding Box(좌표 범위) 및 날짜/액션/팔로우 출연자 필터를 백엔드로 전달
    const {
        data: eventsData,
        isLoading: isEventsLoading,
        isPlaceholderData: isEventsPlaceholderData,
    } = useGetEvents(
        {
            minLat: shouldBypassBounds ? undefined : mapBounds?.minLat,
            maxLat: shouldBypassBounds ? undefined : mapBounds?.maxLat,
            minLng: shouldBypassBounds ? undefined : mapBounds?.minLng,
            maxLng: shouldBypassBounds ? undefined : mapBounds?.maxLng,
            startDate,
            endDate,
            artistId,
            venueId,
            category: categories.length > 0 ? categories : undefined,
            myAction: myActionEnabled ? myAction : undefined,
            followingArtists: followingArtistsEnabled ? true : undefined,
            createdAfter: newEventsSince,
            limit: isPersonalFilterMode ? 100 : isFilteredByEntity ? ENTITY_SEARCH_LIMIT : queryLimit,
        },
        {
            query: {
                enabled:
                    isPersonalFilterMode ||
                    (!rawMyAction && !rawFollowingArtists && !rawNewEventsSince && (isFilteredByEntity || mapBounds !== null)),
                staleTime: 60 * 1000, // 1분간 캐시 유지 (AWS Lambda 및 DS920+ NAS DB 호출 절감)
                placeholderData: (previousData) => previousData, // 지도 이동 중 이전 마커/목록 유지하여 깜빡임 방지
            },
        }
    );

    useViewportSupersetSync({
        viewportFilterKey,
        syncViewportFilterKey,
        shouldBypassBounds,
        isEventsLoading,
        isEventsPlaceholderData,
        hasMore: eventsData?.hasMore,
        hasEventsData: Boolean(eventsData),
        mapBounds,
        queryLimit,
        recordViewportQueryOutcome,
    });

    const rawEvents: EventSummary[] = eventsData?.events || [];
    const filteredEvents: EventSummary[] =
        !shouldBypassBounds && viewportBounds
            ? rawEvents.filter((ev) => {
                const lat = ev.latitude;
                const lng = ev.longitude;
                if (typeof lat !== 'number' || typeof lng !== 'number') return false;
                return (
                    lat >= viewportBounds.minLat &&
                    lat <= viewportBounds.maxLat &&
                    lng >= viewportBounds.minLng &&
                    lng <= viewportBounds.maxLng
                );
            })
            : rawEvents;
    // 출연자/공연장 검색은 서버가 시작 시각순으로 자르므로 목록 정렬(울트라 오렌지 → 참가자순)은 화면에서 담당한다
    const listEvents: EventSummary[] = isFilteredByEntity
        ? [...filteredEvents].sort(compareEventPriority)
        : filteredEvents;

    const {
        data: selectedArtistDetail,
        isLoading: isArtistDetailLoading,
        isError: isArtistDetailError,
        refetch: refetchArtistDetail,
    } = useGetArtistsArtistId(artistId || '', {
        query: {
            enabled: Boolean(artistId),
            staleTime: 60 * 1000,
        },
    });

    const {
        data: selectedVenueDetail,
        isLoading: isVenueDetailLoading,
        isError: isVenueDetailError,
        refetch: refetchVenueDetail,
    } = useGetVenuesVenueId(venueId || '', {
        query: {
            enabled: Boolean(venueId),
            staleTime: 60 * 1000,
        },
    });

    const deleteEventMutation = useDeleteEventsEventId({
        mutation: {
            onSuccess: (_data, { eventId: targetEventId }) => {
                if (useEventStore.getState().selectedEvent?.id === targetEventId) {
                    clearSelection();
                }
                setDismissSeq((prev) => prev + 1);
                clearViewportSuperset();
                queryClient.removeQueries({ queryKey: getGetEventsEventIdQueryKey(targetEventId) });
                queryClient.invalidateQueries({ queryKey: getGetEventsQueryKey() });
                queryClient.invalidateQueries({ queryKey: getGetUsersMeEventsQueryKey() });
                queryClient.invalidateQueries({ queryKey: getGetUsersMeFollowingArtistsEventsQueryKey() });
                toast.success(t('event.deleteSuccess', 'Event deleted successfully.'));
            },
            onError: (err) => {
                toast.apiError(err, t('event.deleteFail', 'Failed to delete event.'));
            },
        },
    });

    const handleDeleteEvent = (targetEventId: string) => {
        if (!targetEventId || deleteEventMutation.isPending) return;
        deleteEventMutation.mutate({ eventId: targetEventId });
    };

    const updateQueryParams = (updates: Record<string, string | null>) => {
        const newParams = new URLSearchParams(searchParams);
        Object.entries(updates).forEach(([key, value]) => {
            if (value === null) {
                newParams.delete(key);
            } else {
                newParams.set(key, value);
            }
        });
        setSearchParams(newParams, { replace: true });
    };

    const handleEventCreated = ({ date, lat, lng }: { date: string; lat?: number; lng?: number }) => {
        if (date && ((startDate && date < startDate) || (endDate && date > endDate))) {
            updateQueryParams({ start: date, end: date });
        }
        if (typeof lat === 'number' && typeof lng === 'number') {
            setMapCenterTarget({ lat, lng });
        }
    };

    const handleDateChange = (start: string, end: string) => {
        updateQueryParams({ start, end });
        clearSelection();
    };

    const handleCategoryChange = (next: EventCategory[]) => {
        updateQueryParams({ category: serializeCategoryParam(next) });
        clearSelection();
    };

    const handleClearMyActionDates = () => {
        updateQueryParams({ start: null, end: null });
        clearSelection();
    };

    const handleClearMyActionFilter = () => {
        updateQueryParams({ myAction: null, newEventsSince: null, start: null, end: null });
        setDismissSeq((prev) => prev + 1);
        clearSelection();
    };

    const handleClearEndDate = () => {
        updateQueryParams({ end: null });
        clearSelection();
    };

    const handleClearFollowingArtistsFilter = () => {
        updateQueryParams({ followingArtists: null, newEventsSince: null, start: null, end: null });
        setDismissSeq((prev) => prev + 1);
        clearSelection();
    };

    const handleShowAllFollowingArtists = () => {
        updateQueryParams({ followingArtists: 'true', newEventsSince: null, start: today, end: null });
        clearSelection();
    };

    const handleSearchByArtist = (artist: { id: string; name: string }) => {
        updateQueryParams({
            start: format(new Date(), 'yyyy-MM-dd'),
            end: null,
            artistId: artist.id,
            artistName: artist.name,
            venueId: null,
            venueName: null,
            myAction: null,
            followingArtists: null,
            newEventsSince: null,
        });
        setDismissSeq((prev) => prev + 1);
        clearSelection();
    };

    const handleSearchByVenue = (venue: { id: string; name: string; lat?: number; lng?: number }) => {
        updateQueryParams({
            start: format(new Date(), 'yyyy-MM-dd'),
            end: null,
            venueId: venue.id,
            venueName: venue.name,
            artistId: null,
            artistName: null,
            myAction: null,
            followingArtists: null,
            newEventsSince: null,
        });
        if (typeof venue.lat === 'number' && typeof venue.lng === 'number') {
            setMapCenterTarget({ lat: venue.lat, lng: venue.lng });
        }
        setDismissSeq((prev) => prev + 1);
        clearSelection();
    };

    const handleClearEntityFilter = () => {
        updateQueryParams({
            artistId: null,
            artistName: null,
            venueId: null,
            venueName: null,
        });
        clearSelection();
    };

    return (
        <div className="flex-1 min-h-0 flex flex-col md:flex-row md:p-6 w-full max-w-[2400px] mx-auto overflow-hidden">
            {/* 모바일에서는 지도와 패널을 겹치고, md 이상에서는 좌우로 배치 */}
            <div className="relative flex-1 min-h-0 md:contents">
            {/* 좌측 사이드바 영역 (기본 목록 / 이벤트 상세 / 이벤트 생성 폼 전환) */}
                    <MapSidebar
                        isAuthenticated={isAuthenticated}
                        personalFilterKey={personalFilterKey}
                        selectionSeq={selectionSeq}
                        dismissSeq={dismissSeq}
                        selectedEvent={selectedEvent}
                        isHiddenOnMobile={mobileView === 'map'}
                        containerRef={sidebarRef}
                        desktopWidth={sidebarWidth}
                        startDate={startDate}
                        today={today}
                        isDeleting={deleteEventMutation.isPending}
                        onClearSelection={clearSelection}
                        onEventCreated={handleEventCreated}
                        onDeleteEvent={handleDeleteEvent}
                        onSearchByArtist={handleSearchByArtist}
                        onSearchByVenue={handleSearchByVenue}
                        renderDefaultContent={({ onOpenForm, onEditEvent }) => (
                            <>
                                <div className="p-4 flex flex-col gap-4 border-b border-border/50 shrink-0">
                                    <DatePicker
                                        startDate={startDate ?? ''}
                                        endDate={endDate ?? ''}
                                        onDateChange={handleDateChange}
                                        onClearDate={
                                            myActionEnabled
                                                ? handleClearMyActionDates
                                                : (followingArtistsEnabled || isFilteredByEntity) && endDate
                                                    ? handleClearEndDate
                                                    : undefined
                                        }
                                        allDatesLabel={t('datePicker.allDates', 'All dates')}
                                        clearLabel={
                                            followingArtistsEnabled || isFilteredByEntity
                                                ? t('datePicker.clearEndDate', 'All onward')
                                                : t('datePicker.allDates', 'All dates')
                                        }
                                    />
                                    <ArtistSearch
                                        selectedArtist={
                                            artistId
                                                ? {
                                                    id: artistId,
                                                    name: selectedArtistDetail?.officialName || artistName || t('eventDetail.loading', 'Loading...'),
                                                }
                                                : null
                                        }
                                        selectedVenue={
                                            venueId
                                                ? {
                                                    id: venueId,
                                                    name: selectedVenueDetail?.officialName || venueName || t('eventDetail.loading', 'Loading...'),
                                                }
                                                : null
                                        }
                                        onSelectArtist={handleSearchByArtist}
                                        onSelectVenue={handleSearchByVenue}
                                        onClearFilter={handleClearEntityFilter}
                                    />
                                    <CategoryFilter selected={categories} onChange={handleCategoryChange} />
                                    {isAuthenticated && (
                                <Button className="w-full bg-gradient-to-r from-primary to-orange-500 hover:from-primary/90 hover:to-orange-500/90 text-white shadow-md transition-all hover:-translate-y-0.5" onClick={onOpenForm}>
                                    <Plus className="w-4 h-4 mr-2" /> {t('buttons.newEvent')}
                                </Button>
                            )}
                        </div>
                        <div className="max-md:shrink-0 md:flex-1 md:min-h-[200px] md:overflow-y-auto">
                            {myActionEnabled && (
                                <section className="p-3.5 border-b border-border bg-card/80 space-y-2 animate-in fade-in duration-200">
                                    <div className="flex items-center justify-between gap-2">
                                        <div className="flex items-center gap-1.5 min-w-0">
                                            {myAction === GetEventsMyAction.bookmarked ? (
                                                <Bookmark className="w-4 h-4 text-amber-500 fill-current shrink-0" />
                                            ) : (
                                                <UserCheck className="w-4 h-4 text-emerald-500 shrink-0" />
                                            )}
                                            <h3 className="text-xs font-bold text-foreground truncate">
                                                {myAction === GetEventsMyAction.bookmarked
                                                    ? t('filter.myEvents.bookmarkedTitle', 'Bookmarked Events')
                                                    : t('filter.myEvents.participatedTitle', 'Participated Events')}
                                            </h3>
                                        </div>
                                        <button
                                            type="button"
                                            onClick={handleClearMyActionFilter}
                                            className="p-1 rounded-full text-muted-foreground hover:bg-muted hover:text-foreground transition-colors shrink-0"
                                            title={t('filter.myEvents.clear', 'Clear')}
                                            aria-label={t('filter.myEvents.clear', 'Clear')}
                                        >
                                            <X className="w-3.5 h-3.5" />
                                        </button>
                                    </div>
                                    <div className="flex items-center justify-between gap-2 text-xs text-muted-foreground">
                                        <span className="truncate">
                                            {startDate && endDate
                                                ? startDate === endDate
                                                    ? startDate
                                                    : `${startDate} ~ ${endDate}`
                                                : t('datePicker.allDates', 'All dates')}
                                        </span>
                                        <span className="font-semibold text-primary shrink-0">
                                            {t('filter.myEvents.count', {
                                                count: filteredEvents.length,
                                                defaultValue: '{{count}}',
                                            })}
                                        </span>
                                    </div>
                                    {eventsData?.hasMore && (
                                        <p className="text-[11px] text-amber-700 dark:text-amber-300 bg-amber-500/10 border border-amber-500/20 rounded-md px-2 py-1">
                                            {t(
                                                'filter.myEvents.hasMoreHint',
                                                'Showing up to 100 events. Use the date picker to narrow the range.'
                                            )}
                                        </p>
                                    )}
                                </section>
                            )}
                            {followingArtistsEnabled && (
                                <section className="p-3.5 border-b border-border bg-card/80 space-y-2 animate-in fade-in duration-200">
                                    <div className="flex items-center justify-between gap-2">
                                        <div className="flex items-center gap-1.5 min-w-0">
                                            {newEventsSinceEnabled ? (
                                                <Sparkles className="w-4 h-4 text-primary shrink-0" />
                                            ) : (
                                                <Heart className="w-4 h-4 text-primary fill-current shrink-0" />
                                            )}
                                            <h3 className="text-xs font-bold text-foreground truncate">
                                                {newEventsSinceEnabled
                                                    ? t('filter.followingArtists.newEventsTitle', 'New Events from Followed Performers')
                                                    : t('filter.followingArtists.title', 'Followed Performers')}
                                            </h3>
                                        </div>
                                        <button
                                            type="button"
                                            onClick={handleClearFollowingArtistsFilter}
                                            className="p-1 rounded-full text-muted-foreground hover:bg-muted hover:text-foreground transition-colors shrink-0"
                                            title={t('filter.myEvents.clear', 'Clear')}
                                            aria-label={t('filter.myEvents.clear', 'Clear')}
                                        >
                                            <X className="w-3.5 h-3.5" />
                                        </button>
                                    </div>
                                    <div className="flex items-center justify-between gap-2 text-xs text-muted-foreground">
                                        <span className="truncate">
                                            {startDate && endDate
                                                ? startDate === endDate
                                                    ? startDate
                                                    : `${startDate} ~ ${endDate}`
                                                : startDate
                                                    ? t('datePicker.fromDateOnward', {
                                                        date: startDate,
                                                        defaultValue: 'From {{date}}',
                                                    })
                                                    : newEventsSinceEnabled
                                                        ? t('filter.followingArtists.newEventsSubtitle', 'Newly added upcoming events')
                                                        : t('datePicker.allDates', 'All dates')}
                                        </span>
                                        <span className="font-semibold text-primary shrink-0">
                                            {t('filter.myEvents.count', {
                                                count: filteredEvents.length,
                                                defaultValue: '{{count}}',
                                            })}
                                        </span>
                                    </div>
                                    {newEventsSinceEnabled && (
                                        <div className="flex justify-end">
                                            <button
                                                type="button"
                                                onClick={handleShowAllFollowingArtists}
                                                className="text-[11px] font-medium text-primary hover:underline"
                                            >
                                                {t('filter.followingArtists.viewAllFollowing', 'View all followed')}
                                            </button>
                                        </div>
                                    )}
                                    {eventsData?.hasMore && (
                                        <p className="text-[11px] text-amber-700 dark:text-amber-300 bg-amber-500/10 border border-amber-500/20 rounded-md px-2 py-1">
                                            {t(
                                                'filter.myEvents.hasMoreHint',
                                                'Showing up to 100 events. Use the date picker to narrow the range.'
                                            )}
                                        </p>
                                    )}
                                </section>
                            )}
                            {followingArtistsEnabled && (
                                <FollowingArtistsInfoCard
                                    resetKey="following"
                                    defaultCollapsed={true}
                                    onSelectArtist={handleSearchByArtist}
                                />
                            )}
                            {artistId && (
                                <ArtistInfoCard
                                    artistId={artistId}
                                    artist={selectedArtistDetail}
                                    initialName={artistName}
                                    isLoading={isArtistDetailLoading}
                                    isError={isArtistDetailError}
                                    onRetry={() => {
                                        void refetchArtistDetail();
                                    }}
                                    onClear={handleClearEntityFilter}
                                />
                            )}
                            {venueId && (
                                <VenueInfoCard
                                    venue={selectedVenueDetail}
                                    initialName={venueName}
                                    isLoading={isVenueDetailLoading}
                                    isError={isVenueDetailError}
                                    onRetry={() => {
                                        void refetchVenueDetail();
                                    }}
                                    onCenterMap={(coords) => {
                                        setMapCenterTarget(coords);
                                        setMobileView('map');
                                    }}
                                    onClear={handleClearEntityFilter}
                                />
                            )}
                            {isFilteredByEntity && eventsData?.hasMore && !isEventsPlaceholderData && (
                                <p className="mx-3.5 mt-3 text-[11px] text-amber-700 dark:text-amber-300 bg-amber-500/10 border border-amber-500/20 rounded-md px-2 py-1">
                                    {t('filter.entitySearch.hasMoreHint', {
                                        count: ENTITY_SEARCH_LIMIT,
                                        defaultValue:
                                            'Showing the {{count}} nearest upcoming events. Narrow the range with the date picker to see later ones.',
                                    })}
                                </p>
                            )}
                            <EventList
                                events={isPersonalFilterMode && isEventsPlaceholderData ? [] : listEvents}
                                loading={isEventsLoading || (isPersonalFilterMode && isEventsPlaceholderData)}
                                emptyTitle={
                                    newEventsSinceEnabled
                                        ? t('filter.followingArtists.newEventsEmpty', 'No new events to display')
                                        : followingArtistsEnabled
                                            ? t('filter.followingArtists.empty', 'No upcoming events')
                                            : myActionEnabled
                                                ? myAction === GetEventsMyAction.bookmarked
                                                    ? t('filter.myEvents.emptyBookmarked', 'No bookmarked events')
                                                    : t('filter.myEvents.emptyParticipated', 'No participated events')
                                                : undefined
                                }
                                emptyDescription={
                                    newEventsSinceEnabled
                                        ? t(
                                            'filter.followingArtists.newEventsEmptyDesc',
                                            'Switch to all followed events or select another date range.'
                                        )
                                        : followingArtistsEnabled
                                            ? t(
                                                'filter.followingArtists.emptyDesc',
                                                'Your followed performers have no events after the selected date. Try another date.'
                                            )
                                            : myActionEnabled
                                                ? myAction === GetEventsMyAction.bookmarked
                                                    ? t('filter.myEvents.emptyBookmarkedDesc', 'Bookmark events you\'re interested in to view them together on the map and list.')
                                                    : t('filter.myEvents.emptyParticipatedDesc', 'Mark events you\'re attending or have attended to view them together on the map and list.')
                                                : undefined
                                }
                                onEventEdit={isAuthenticated ? onEditEvent : undefined}
                                onEventDelete={isAuthenticated ? handleDeleteEvent : undefined}
                            />
                            {/* md 이상에서는 AppContent의 푸터가 같은 소개와 링크를 표시 */}
                            <div className="md:hidden flex flex-col gap-2 p-4 border-t border-border">
                                <p className="text-center text-xs text-muted-foreground">{t('seo.description')}</p>
                                <ContactLinks className="justify-center" />
                            </div>
                        </div>
                    </>
                )}
            />

                        <div
                            aria-label={t('nav.resizeSidebar', 'Resize sidebar')}
                            {...sidebarResizeHandleProps}
                            className="hidden md:flex w-4 shrink-0 cursor-col-resize touch-none select-none items-center justify-center group focus-visible:outline-none"
                        >
                            <div className="h-12 w-1 rounded-full bg-border transition-colors group-hover:bg-primary/60 group-focus-visible:bg-primary group-active:bg-primary" />
                        </div>

                        {/* 중앙 지도 영역 */}
                        <main className="h-full md:h-auto md:flex-1 md:min-w-0 md:min-h-0 bg-card md:rounded-xl md:border md:border-border overflow-hidden md:shadow-md relative z-0 transition-all duration-500 w-full">
                            <EventMap
                                events={isPersonalFilterMode && isEventsPlaceholderData ? [] : filteredEvents}
                                activeFilterKey={
                                    followingArtistsEnabled
                                        ? newEventsSince
                                            ? `followingArtists:new:${newEventsSince}`
                                            : 'followingArtists'
                                        : myActionEnabled
                                            ? myAction
                                            : undefined
                                }
                                isFilterDataReady={isPersonalFilterMode && !isEventsLoading && !isEventsPlaceholderData}
                                onArtistSelect={handleSearchByArtist}
                                onVenueSelect={handleSearchByVenue}
                            />
                        </main>
            </div>

            <nav className="md:hidden shrink-0 grid grid-cols-2 border-t border-border bg-background pb-[env(safe-area-inset-bottom)]">
                {(['map', 'panel'] as const).map((view) => {
                    const Icon = view === 'map' ? MapIcon : selectedEvent ? Info : List;
                    return (
                        <button
                            key={view}
                            type="button"
                            aria-pressed={mobileView === view}
                            onClick={() => setMobileView(view)}
                            className={cn(
                                'h-14 flex flex-col items-center justify-center gap-0.5 text-xs font-semibold transition-colors',
                                mobileView === view ? 'text-primary bg-primary/10' : 'text-muted-foreground'
                            )}
                        >
                            <Icon className="w-5 h-5" />
                            {view === 'map'
                                ? t('nav.map', 'Map')
                                : selectedEvent
                                    ? t('nav.detail', 'Details')
                                    : t('nav.list', 'List')}
                        </button>
                    );
                })}
            </nav>
        </div>
    );
}
