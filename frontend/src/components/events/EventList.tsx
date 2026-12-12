import { useTranslation } from 'react-i18next';
import MascotEventBadge from '../common/MascotEventBadge';
import EventCategoryBadge from './EventCategoryBadge';
import { useAuth } from '../../context/AuthContext';
import { useEventStore } from '../../store/useEventStore';
import { Button } from '../ui/button';
import { Edit2, Trash2, MapPin, Clock, Users } from 'lucide-react';
import { formatEventPeriod, formatEventTimeRange } from '../../lib/utils';
import type { EventSummary } from '../../api/generated/model';
import UltraOrangeIcon from '../common/UltraOrangeIcon';
import { getUltraOrangeCount } from '../../lib/ultraOrange';

interface EventListProps {
    events: EventSummary[];
    loading: boolean;
    emptyTitle?: string;
    emptyDescription?: string;
    onEventEdit?: (event: EventSummary) => void;
    onEventDelete?: (id: string) => void;
}

function EventList({ events, loading, emptyTitle, emptyDescription, onEventEdit, onEventDelete }: EventListProps) {
    const { t, i18n } = useTranslation();
    const { user } = useAuth();
    const selectedEvent = useEventStore((state) => state.selectedEvent);
    const selectEvent = useEventStore((state) => state.selectEvent);

    if (loading) {
        return <div className="p-8 text-center text-muted-foreground animate-pulse">{t('eventList.loading')}</div>;
    }

    if (events.length === 0) {
        return (
            <div className="flex flex-col items-center justify-center p-8 text-center text-muted-foreground space-y-2">
                <p className="text-base font-medium text-foreground">{emptyTitle || t('eventList.empty.line1')}</p>
                <p className="text-sm">{emptyDescription || t('eventList.empty.line2')}</p>
            </div>
        );
    }

    return (
        <div className="flex flex-col w-full bg-background">
            <div className="p-4 border-b border-border bg-muted/30">
                <h3 className="text-lg font-bold text-primary flex items-center gap-2">
                    {t('eventList.title')}
                    <span className="bg-primary/10 text-primary px-2 py-0.5 rounded-full text-xs font-semibold">
                        {events.length}
                    </span>
                </h3>
            </div>

            <div className="w-full">
                <div className="p-3 space-y-3">
                    {events.map((event) => {
                        const isSelected = selectedEvent?.id === event.id;
                        const canDelete = Boolean(
                            user &&
                            (user.role === 'ADMIN' ||
                                (event.status === 'PENDING' && (!event.authorId || event.authorId === user.id)))
                        );
                        const canEdit = Boolean(
                            user && (event.status === 'APPROVED' || canDelete)
                        );
                        const { formattedDate, formattedStart, formattedEnd } = formatEventTimeRange(
                            event,
                            i18n.language,
                            false
                        );
                        const period = formatEventPeriod(event, i18n.language, false);
                        return (
                            <div
                                key={event.id}
                                className={`group relative p-4 rounded-xl border transition-all cursor-pointer hover:shadow-md ${isSelected
                                    ? 'bg-primary/5 border-primary ring-1 ring-primary'
                                    : 'bg-card border-border hover:border-primary/50'
                                    }`}
                                onClick={() => selectEvent(event)}
                            >
                                <div className="flex justify-between items-start gap-4 mb-2 min-w-0">
                                    <h4 className={`font-bold leading-tight min-w-0 flex-1 break-words ${isSelected ? 'text-primary' : 'text-foreground group-hover:text-primary transition-colors'}`}>
                                        <EventCategoryBadge category={event.category} className="mr-1.5 align-middle" />
                                        {event.title}
                                        <MascotEventBadge eventId={event.id} className="ml-1.5 align-middle" />
                                    </h4>

                                        {((canEdit && onEventEdit) || (canDelete && onEventDelete)) && (
                                            <div className="flex items-center gap-1 shrink-0 [@media(hover:hover)]:opacity-0 [@media(hover:hover)]:group-hover:opacity-100 focus-within:opacity-100 transition-opacity">
                                                    { canEdit && onEventEdit && (
                                                        <Button
                                                            variant="ghost"
                                                            size="icon"
                                                            className="h-8 w-8 text-muted-foreground hover:text-primary hover:bg-primary/10"
                                                            onClick={(e) => {
                                                                e.stopPropagation();
                                                                onEventEdit(event);
                                                            }}
                                                            title={t('buttons.edit')}
                                                        >
                                                            <Edit2 className="h-4 w-4" />
                                                        </Button>
                                                    )}
                                                    { canDelete && onEventDelete && (
                                                        <Button
                                                            variant="ghost"
                                                            size="icon"
                                                            className="h-8 w-8 text-muted-foreground hover:text-destructive hover:bg-destructive/10"
                                                            onClick={(e) => {
                                                                e.stopPropagation();
                                                                if (event.id) onEventDelete(event.id);
                                                            }}
                                                            title={t('buttons.delete')}
                                                        >
                                                            <Trash2 className="h-4 w-4" />
                                                        </Button>
                                                    )}
                                            </div>
                                        )}
                                </div>

                                <div className="space-y-1.5 text-sm">
                                    <div className="flex items-center justify-between gap-2 text-muted-foreground">
                                        <div className="flex items-start gap-2 min-w-0">
                                            <MapPin className="h-4 w-4 shrink-0 mt-0.5 text-primary/70" />
                                            <span className="truncate">
                                                {event.venueName || (event.venueId ? 'Venue: ' + event.venueId.split('-')[0] + '...' : 'Location TBD')}
                                            </span>
                                        </div>
                                        <div className="flex items-center gap-1 shrink-0">
                                            {getUltraOrangeCount(event) > 0 && (
                                                <span
                                                    className="inline-flex items-center gap-0.5 text-xs font-bold text-white bg-orange-500 px-1.5 py-0.5 rounded-full"
                                                    title={t('ultraOrange.activeCount', { count: getUltraOrangeCount(event), defaultValue: '{{count}} UO' })}
                                                >
                                                    <UltraOrangeIcon className="h-3 w-3" />
                                                    {getUltraOrangeCount(event)}
                                                </span>
                                            )}
                                            {typeof event.attendeeCount === 'number' && (
                                                <span className="inline-flex items-center gap-1 text-xs font-medium text-primary bg-primary/10 px-2 py-0.5 rounded-full shrink-0">
                                                    <Users className="h-3 w-3" />
                                                    {event.attendeeCount}
                                                </span>
                                            )}
                                        </div>
                                    </div>

                                    <div className="flex items-start gap-2 text-muted-foreground min-w-0">
                                        <Clock className="h-4 w-4 shrink-0 mt-0.5 text-primary/70" />
                                        <span className="min-w-0 break-words">
                                            {period ? (
                                                <span>{period.dateRange}{period.hours && ` · ${period.hours}`}</span>
                                            ) : (
                                                <>
                                                    {formattedStart && (
                                                        <span className="mr-1">
                                                            <span className="text-[10px] font-semibold uppercase tracking-wider opacity-70 border border-border rounded px-1">
                                                                {t('eventList.timePrefix.start')}
                                                            </span>{' '}
                                                            {formattedStart}
                                                        </span>
                                                    )}
                                                    {formattedStart && formattedEnd && <span className="mx-1 text-border">|</span>}
                                                    {formattedEnd && (
                                                        <span>
                                                            <span className="text-[10px] font-semibold uppercase tracking-wider opacity-70 border border-border rounded px-1">
                                                                {t('eventList.timePrefix.end')}
                                                            </span>{' '}
                                                            {formattedEnd}
                                                        </span>
                                                    )}
                                                    {!formattedStart && !formattedEnd && (
                                                        <span className="inline-flex items-center gap-1.5 flex-wrap">
                                                            {formattedDate && <span>{formattedDate}</span>}
                                                            <span className="text-[10px] font-semibold uppercase tracking-wider opacity-70 border border-border rounded px-1">
                                                                {t('eventList.timePrefix.tbd')}
                                                            </span>
                                                        </span>
                                                    )}
                                                </>
                                            )}
                                        </span>
                                    </div>
                                </div>
                            </div>
                        );
                    })}
                </div>
            </div>
        </div>
    );
}

export default EventList;
