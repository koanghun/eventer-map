import { useState } from 'react';
import LatLngOverlay from './LatLngOverlay';
import MascotEventBadge from '../common/MascotEventBadge';
import EventCategoryBadge from '../events/EventCategoryBadge';
import { useTranslation } from 'react-i18next';
import { MapPin, Calendar, Users, Mic2, ExternalLink, X } from 'lucide-react';
import { useGetEventsEventId } from '../../api/generated/events/events';
import { cn, formatEventPeriod, formatEventTimeRange } from '../../lib/utils';
import type { EventSummary } from '../../api/generated/model';

const COLLAPSED_ARTIST_COUNT = 6;

interface SingleEventInfoWindowProps {
    event: EventSummary;
    position: { lat: number; lng: number };
    offsetPx?: number;
    onClose: () => void;
    onArtistSelect?: (artist: { id: string; name: string }) => void;
    onVenueSelect?: (venue: { id: string; name: string; lat?: number; lng?: number }) => void;
}

export default function SingleEventInfoWindow({
    event,
    position,
    offsetPx = 32,
    onClose,
    onArtistSelect,
    onVenueSelect,
}: SingleEventInfoWindowProps) {
    const { t, i18n } = useTranslation();

    const { data: eventData } = useGetEventsEventId(event.id || '', {
        query: {
            enabled: !!event.id,
        },
    });

    const venueId = eventData?.venue?.id || event.venueId;
    const rawVenueName = eventData?.venue?.officialName || event.venueName;
    const venueName = rawVenueName || t('eventDetail.venueUnknown', 'Venue TBD');
    const artists = eventData?.artists?.filter((a) => Boolean(a.officialName)) || [];
    const attendeeCount = eventData?.attendeeCount ?? event.attendeeCount;
    const [artistsExpanded, setArtistsExpanded] = useState(false);
    const hiddenArtistCount = artists.length - COLLAPSED_ARTIST_COUNT;
    const canCollapseArtists = hiddenArtistCount > 0;
    const visibleArtists = canCollapseArtists && !artistsExpanded ? artists.slice(0, COLLAPSED_ARTIST_COUNT) : artists;

    const date = eventData?.date ?? event.date;
    const startTime = eventData?.startTime ?? event.startTime;
    const endTime = eventData?.endTime ?? event.endTime;
    const { formattedDate, formattedStart, formattedEnd } = formatEventTimeRange(
        { date, startTime, endTime },
        i18n.language,
        true
    );
    const period = formatEventPeriod(
        {
            eventType: eventData?.eventType ?? event.eventType,
            date,
            endDate: eventData?.endDate ?? event.endDate,
            startTime,
            endTime,
        },
        i18n.language,
        true
    );

    return (
        <LatLngOverlay lat={position.lat} lng={position.lng} mapPaneName="floatPane">
            <div
                style={{ bottom: `${offsetPx}px` }}
                className="absolute left-0 -translate-x-1/2 z-50"
            >
                <div className="min-w-[280px] max-w-[340px] font-sans bg-background text-foreground rounded-2xl shadow-2xl border border-border relative animate-in zoom-in-95 duration-200">
                    {/* Speech Bubble Arrow Tail */}
                    <div className="absolute bottom-[-6px] left-1/2 -translate-x-1/2 w-3 h-3 bg-background border-r border-b border-border rotate-45" />

                    {/* Header */}
                    <div className="bg-muted/30 p-3.5 border-b border-border rounded-t-2xl flex justify-between items-start gap-3">
                        <h3 className="font-bold text-base text-primary min-w-0 flex-1 break-words leading-snug">
                            <EventCategoryBadge category={eventData?.category ?? event.category} className="mr-1.5 align-middle" />
                            {event.title}
                            <MascotEventBadge eventId={event.id} className="ml-1.5 align-middle" />
                        </h3>
                        <button
                            type="button"
                            className="p-1 rounded-full text-muted-foreground hover:bg-muted hover:text-foreground transition-colors shrink-0"
                            onClick={onClose}
                            title={t('buttons.close', 'Close')}
                            aria-label={t('buttons.close', 'Close')}
                        >
                            <X className="w-4 h-4" />
                        </button>
                    </div>

                    {/* Body */}
                    <div className="p-3.5 space-y-2.5 text-sm">
                        <div className="flex items-start gap-2.5">
                            <MapPin className="w-4 h-4 text-primary/70 mt-0.5 shrink-0" />
                            <div className="flex items-center gap-1.5 flex-wrap min-w-0 flex-1">
                                {venueId && rawVenueName && onVenueSelect ? (
                                    <button
                                        type="button"
                                        onClick={() =>
                                            onVenueSelect({
                                                id: venueId,
                                                name: rawVenueName,
                                                lat: position.lat,
                                                lng: position.lng,
                                            })
                                        }
                                        className="text-left text-foreground hover:text-primary hover:underline underline-offset-2 transition-colors min-w-0 max-w-full break-words font-medium cursor-pointer"
                                        title={t('eventDetail.searchByVenue', 'Search by this venue (from today)')}
                                    >
                                        {venueName}
                                    </button>
                                ) : (
                                    <span className="text-foreground min-w-0 max-w-full break-words font-medium">
                                        {venueName}
                                    </span>
                                )}
                                {rawVenueName && (
                                    <a
                                        href={`https://www.google.com/maps/search/?api=1&query=${encodeURIComponent(rawVenueName)}`}
                                        target="_blank"
                                        rel="noopener noreferrer"
                                        className="text-muted-foreground hover:text-primary transition-colors shrink-0"
                                        title={t('eventDetail.mapLink', 'View on Google Maps')}
                                        aria-label={t('eventDetail.mapLink', 'View on Google Maps')}
                                    >
                                        <ExternalLink className="w-3.5 h-3.5" />
                                    </a>
                                )}
                            </div>
                        </div>

                        {artists.length > 0 && (
                            <div className="flex items-start gap-2.5">
                                <Mic2 className="w-4 h-4 text-primary/70 mt-0.5 shrink-0" />
                                <div
                                    className={cn(
                                        'flex flex-wrap items-center gap-x-1.5 gap-y-1 min-w-0 flex-1',
                                        artistsExpanded && 'max-h-48 overflow-y-auto overscroll-contain pr-1'
                                    )}
                                >
                                    {visibleArtists.map((a, idx) => {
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
                                                    <span className="text-foreground font-medium min-w-0 break-words">{label}</span>
                                                )}
                                                {(idx < visibleArtists.length - 1 || (canCollapseArtists && !artistsExpanded)) && (
                                                    <span className="text-muted-foreground shrink-0">,</span>
                                                )}
                                            </span>
                                        );
                                    })}
                                    {canCollapseArtists && (
                                        <button
                                            type="button"
                                            onClick={() => setArtistsExpanded((v) => !v)}
                                            aria-expanded={artistsExpanded}
                                            className="text-xs font-medium text-primary hover:underline underline-offset-2 cursor-pointer shrink-0"
                                        >
                                            {artistsExpanded
                                                ? t('eventDetail.showFewerArtists')
                                                : t('eventDetail.showMoreArtists', { count: hiddenArtistCount })}
                                        </button>
                                    )}
                                </div>
                            </div>
                        )}

                        <div className="flex items-start gap-2.5">
                            <Calendar className="w-4 h-4 text-primary/70 mt-0.5 shrink-0" />
                            <div className="text-foreground flex flex-wrap items-center gap-x-1.5 gap-y-1 min-w-0 flex-1">
                                {period ? (
                                    <span>{period.dateRange}{period.hours && ` · ${period.hours}`}</span>
                                ) : (
                                    <>
                                        {formattedStart && (
                                            <span>
                                                <span className="text-[10px] font-semibold uppercase tracking-wider opacity-70 border border-border rounded px-1 mr-1">
                                                    {t('eventList.timePrefix.start')}
                                                </span>
                                                {formattedStart}
                                            </span>
                                        )}
                                        {formattedStart && formattedEnd && <span className="text-border">|</span>}
                                        {formattedEnd && (
                                            <span>
                                                <span className="text-[10px] font-semibold uppercase tracking-wider opacity-70 border border-border rounded px-1 mr-1">
                                                    {t('eventList.timePrefix.end')}
                                                </span>
                                                {formattedEnd}
                                            </span>
                                        )}
                                        {!formattedStart && !formattedEnd && (
                                            <span className="inline-flex items-center gap-1.5 flex-wrap">
                                                <span>{formattedDate || t('eventDetail.dateUnknown', 'Date TBD')}</span>
                                                <span className="text-[10px] font-semibold uppercase tracking-wider opacity-70 border border-border rounded px-1">
                                                    {t('eventList.timePrefix.tbd')}
                                                </span>
                                            </span>
                                        )}
                                    </>
                                )}
                            </div>
                        </div>

                        {typeof attendeeCount === 'number' && (
                            <div className="flex items-center gap-2.5">
                                <Users className="w-4 h-4 text-primary/70 shrink-0" />
                                <span className="text-foreground font-medium">
                                    {attendeeCount}
                                </span>
                            </div>
                        )}
                    </div>
                </div>
            </div>
        </LatLngOverlay>
    );
}
