import { useState, useRef } from 'react';
import { ArrowLeft, Save, Plus, Trash2, Loader2, Calendar as CalendarIcon, MapPin, Check, X, Mic2 } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { useDebounce } from 'use-debounce';
import { Button } from '../ui/button';
import { Input } from '../ui/input';
import { Label } from '../ui/label';
import { ScrollArea } from '../ui/scroll-area';
import {
    usePostEvents,
    usePutEventsEventId,
    useGetEventsEventId,
    getGetEventsQueryKey,
    getGetEventsEventIdQueryKey,
} from '../../api/generated/events/events';
import {
    useCreateModificationRequest,
    getListModificationRequestsQueryKey,
} from '../../api/generated/modification-requests/modification-requests';
import { getGetUsersMeFollowingArtistsEventsQueryKey } from '../../api/generated/user/user';
import { useGetVenuesSearch } from '../../api/generated/venues/venues';
import { useGetArtists } from '../../api/generated/artists/artists';
import { useQueryClient } from '@tanstack/react-query';
import { useAuth } from '../../context/AuthContext';
import { useEventStore } from '../../store/useEventStore';
import { toast } from '../../store/useToastStore';
import { format, parseISO } from 'date-fns';
import { Popover, PopoverContent, PopoverTrigger } from '../ui/popover';
import { Calendar } from '../ui/calendar';
import { cn, isValidEventTime, normalizeVenueName } from '../../lib/utils';
import ArtistFormPane from './ArtistFormPane';
import VenueFormPane from './VenueFormPane';
import { RelatedLinksInput } from '../common/RelatedLinksInput';
import { useSessionStorageSync } from '../../hooks/useSessionStorageSync';
import { useClickOutside } from '../../hooks/useClickOutside';
import type { Artist, ArtistSummary, Event, EventCategory, EventInput, EventSummary, EventType, Venue, VenueSummary } from '../../api/generated/model';
import { EVENT_CATEGORIES, toEventCategory } from '../../lib/eventCategory';
import { TimeSelect } from './TimeSelect';

const EVENT_FORM_DRAFT_KEY = 'eventer_map_event_form_draft';

function toLocalDateStr(iso?: string, dateStr?: string): string {
    if (dateStr && /^\d{4}-\d{2}-\d{2}$/.test(dateStr)) return dateStr;
    if (!iso) return '';
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return '';
    return format(d, 'yyyy-MM-dd');
}

function toLocalTimeStr(iso?: string): string {
    if (!isValidEventTime(iso)) return '';
    const d = new Date(iso);
    return format(d, 'HH:mm');
}

interface EventFormDraft {
    title: string;
    eventType: EventType;
    category: EventCategory;
    date: string;
    endDate: string;
    doorsOpen: string;
    startTime: string;
    endTime: string;
    venueId: string;
    venueQuery: string;
    selectedVenue: VenueSummary | null;
    selectedArtists: ArtistSummary[];
    links: string[];
}

function loadEventFormDraft(): EventFormDraft | null {
    try {
        const raw = sessionStorage.getItem(EVENT_FORM_DRAFT_KEY);
        if (!raw) return null;
        return JSON.parse(raw) as EventFormDraft;
    } catch {
        return null;
    }
}

function resolveEventCoords(
    event: Event | undefined,
    fallbackLat: number | undefined,
    fallbackLng: number | undefined
): { lat: number | undefined; lng: number | undefined } {
    return {
        lat: event?.venue?.latitude ?? fallbackLat,
        lng: event?.venue?.longitude ?? fallbackLng,
    };
}

function buildInitialFormState(
    editingEvent: (EventSummary & Partial<Event>) | null | undefined,
    eventDetail: Event | undefined,
    initialDate?: string
): EventFormDraft {
    const isEditMode = Boolean(editingEvent?.id);
    if (!isEditMode) {
        const draft = loadEventFormDraft();
        return {
            title: draft?.title ?? '',
            eventType: draft?.eventType === 'PERIOD' ? 'PERIOD' : 'SINGLE',
            category: toEventCategory(draft?.category),
            date: draft?.date || initialDate || '',
            endDate: draft?.endDate ?? '',
            doorsOpen: draft?.doorsOpen ?? '',
            startTime: draft?.startTime ?? '',
            endTime: draft?.endTime ?? '',
            venueId: draft?.venueId ?? '',
            venueQuery: draft?.venueQuery ?? '',
            selectedVenue: draft?.selectedVenue ?? null,
            selectedArtists: Array.isArray(draft?.selectedArtists) ? draft.selectedArtists : [],
            links: Array.isArray(draft?.links) && draft.links.length > 0 ? draft.links : [''],
        };
    }

    const summaryVenue: VenueSummary | null = editingEvent?.venue
        ? editingEvent.venue
        : editingEvent?.venueId || editingEvent?.venueName
            ? {
                id: editingEvent.venueId,
                officialName: editingEvent.venueName,
                latitude: editingEvent.latitude,
                longitude: editingEvent.longitude,
            }
            : null;

    const resolvedVenue = eventDetail?.venue ?? summaryVenue;
    const detailDate = eventDetail
        ? toLocalDateStr(
            eventDetail.startTime || eventDetail.openingTime || eventDetail.endTime,
            eventDetail.date
        )
        : '';
    const summaryDate = toLocalDateStr(
        editingEvent?.startTime || editingEvent?.openingTime || editingEvent?.endTime,
        editingEvent?.date
    );

    const timeSource = eventDetail ?? editingEvent;
    const resolvedArtists = Array.isArray(eventDetail?.artists)
        ? eventDetail.artists
        : Array.isArray(editingEvent?.artists)
            ? editingEvent.artists
            : [];
    const resolvedLinks = eventDetail
        ? Array.isArray(eventDetail.relatedLinks) && eventDetail.relatedLinks.length > 0
            ? eventDetail.relatedLinks
            : ['']
        : Array.isArray(editingEvent?.relatedLinks) && editingEvent.relatedLinks.length > 0
            ? editingEvent.relatedLinks
            : [''];

    return {
        title: eventDetail?.title ?? editingEvent?.title ?? '',
        eventType: (eventDetail?.eventType ?? editingEvent?.eventType) === 'PERIOD' ? 'PERIOD' : 'SINGLE',
        category: toEventCategory(eventDetail?.category ?? editingEvent?.category),
        date: detailDate || summaryDate || initialDate || '',
        endDate: eventDetail?.endDate ?? editingEvent?.endDate ?? '',
        doorsOpen: toLocalTimeStr(timeSource?.openingTime),
        startTime: toLocalTimeStr(timeSource?.startTime),
        endTime: toLocalTimeStr(timeSource?.endTime),
        venueId: resolvedVenue?.id ?? '',
        venueQuery: resolvedVenue?.officialName ?? '',
        selectedVenue: resolvedVenue,
        selectedArtists: resolvedArtists,
        links: resolvedLinks,
    };
}

function buildEventModificationProposedData(params: {
    editingEvent: EventSummary & Partial<Event>;
    eventDetail?: Event;
    title: string;
    category: EventCategory;
    isPeriod: boolean;
    date: string;
    endDate: string;
    doorsOpen: string;
    startTime: string;
    endTime: string;
    venueId: string;
    venueQuery: string;
    selectedVenue: VenueSummary | null;
    selectedArtists: ArtistSummary[];
    artistIds: string[];
    links: string[];
}): Record<string, unknown> {
    const {
        editingEvent,
        eventDetail,
        title,
        category,
        isPeriod,
        date,
        endDate,
        doorsOpen,
        startTime,
        endTime,
        venueId,
        venueQuery,
        selectedVenue,
        selectedArtists,
        artistIds,
        links,
    } = params;
    const orig = eventDetail || editingEvent;
    const proposedData: Record<string, unknown> = {};

    const origTitle = (orig?.title ?? '').trim();
    if (title.trim() !== origTitle) {
        proposedData.title = title.trim();
    }

    if (category !== toEventCategory(orig?.category)) {
        proposedData.category = category;
    }

    const origDate = toLocalDateStr(
        orig?.startTime || orig?.openingTime || orig?.endTime,
        orig?.date
    );
    if (date !== origDate) {
        proposedData.date = date;
    }

    if (isPeriod) {
        if (endDate !== (orig?.endDate ?? '')) {
            proposedData.endDate = endDate;
        }
    } else {
        const origDoorsOpen = toLocalTimeStr(orig?.openingTime);
        if (doorsOpen !== origDoorsOpen) {
            proposedData.openingTime = doorsOpen;
        }
    }

    const origStartTime = toLocalTimeStr(orig?.startTime);
    if (startTime !== origStartTime) {
        proposedData.startTime = startTime;
    }

    const origEndTime = toLocalTimeStr(orig?.endTime);
    if (endTime !== origEndTime) {
        proposedData.endTime = endTime;
    }

    const origVenueId =
        eventDetail?.venue?.id ??
        editingEvent?.venue?.id ??
        editingEvent?.venueId ??
        '';
    if (venueId !== origVenueId) {
        proposedData.venueId = venueId;
        const vName = selectedVenue?.officialName || venueQuery.trim();
        if (vName) {
            proposedData.venueName = vName;
        }
    }

    const origArtists = Array.isArray(eventDetail?.artists)
        ? eventDetail.artists
        : Array.isArray(editingEvent?.artists)
            ? editingEvent.artists
            : [];
    const origArtistIds = origArtists
        .map((a) => a.id)
        .filter((id): id is string => Boolean(id));
    const sortedOrigArtists = [...origArtistIds].sort();
    const sortedNextArtists = [...artistIds].sort();
    if (
        sortedOrigArtists.length !== sortedNextArtists.length ||
        sortedOrigArtists.some((id, idx) => id !== sortedNextArtists[idx])
    ) {
        proposedData.artistIds = artistIds;
        proposedData.artistNames = selectedArtists
            .map((a) => a.officialName)
            .filter((name): name is string => Boolean(name));
    }

    const origLinks = (
        Array.isArray(eventDetail?.relatedLinks)
            ? eventDetail.relatedLinks
            : Array.isArray(editingEvent?.relatedLinks)
                ? editingEvent.relatedLinks
                : []
    )
        .map((l) => l.trim())
        .filter(Boolean);
    const cleanedLinks = links.map((l) => l.trim()).filter(Boolean);
    if (
        origLinks.length !== cleanedLinks.length ||
        origLinks.some((l, idx) => l !== cleanedLinks[idx])
    ) {
        proposedData.relatedLinks = cleanedLinks;
    }

    return proposedData;
}

interface EventFormPaneProps {
    editingEvent?: (EventSummary & Partial<Event>) | null;
    initialDate?: string;
    onCreated?: (info: { date: string; lat?: number; lng?: number }) => void;
    onDelete?: () => void;
    isDeleting?: boolean;
    onClose: () => void;
}

interface EventFormPaneContentProps extends EventFormPaneProps {
    eventDetail?: Event;
    isLoadingEventDetail: boolean;
}

export default function EventFormPane(props: EventFormPaneProps) {
    const isEditMode = Boolean(props.editingEvent?.id);
    const { data: eventDetail, isFetching: isLoadingEventDetail } = useGetEventsEventId(
        props.editingEvent?.id || '',
        {
            query: {
                enabled: isEditMode && Boolean(props.editingEvent?.id),
            },
        }
    );
    const resolvedEventDetail = isEditMode ? eventDetail : undefined;
    const formKey = isEditMode
        ? `${props.editingEvent!.id}:${resolvedEventDetail ? 'detail' : 'summary'}`
        : 'new';

    return (
        <EventFormPaneContent
            key={formKey}
            {...props}
            eventDetail={resolvedEventDetail}
            isLoadingEventDetail={isLoadingEventDetail}
        />
    );
}

function EventFormPaneContent({
    editingEvent,
    initialDate,
    eventDetail,
    isLoadingEventDetail,
    onCreated,
    onDelete,
    isDeleting = false,
    onClose,
}: EventFormPaneContentProps) {
    const { t } = useTranslation();
    const { user } = useAuth();
    const queryClient = useQueryClient();

    const isEditMode = Boolean(editingEvent?.id);
    const [initialState] = useState<EventFormDraft>(() =>
        buildInitialFormState(editingEvent, eventDetail, initialDate)
    );

    // Form fields (initialized from editingEvent/eventDetail in edit mode, or browser sessionStorage draft in create mode)
    const [title, setTitle] = useState(initialState.title);
    const [eventType, setEventType] = useState<EventType>(initialState.eventType);
    const [category, setCategory] = useState<EventCategory>(initialState.category);
    const [date, setDate] = useState(initialState.date);
    const [endDate, setEndDate] = useState(initialState.endDate);
    const isPeriod = eventType === 'PERIOD';
    const [doorsOpen, setDoorsOpen] = useState(initialState.doorsOpen);
    const [startTime, setStartTime] = useState(initialState.startTime);
    const [endTime, setEndTime] = useState(initialState.endTime);
    const [venueId, setVenueId] = useState(initialState.venueId);
    const [venueQuery, setVenueQuery] = useState(initialState.venueQuery);
    const [selectedVenue, setSelectedVenue] = useState<VenueSummary | null>(initialState.selectedVenue);
    const [selectedArtists, setSelectedArtists] = useState<ArtistSummary[]>(initialState.selectedArtists);
    const [links, setLinks] = useState<string[]>(initialState.links);

    // Venue autocomplete & New Venue sub-pane state
    const [isVenueDropdownOpen, setIsVenueDropdownOpen] = useState(false);
    const [isVenueComposing, setIsVenueComposing] = useState(false);
    const [venueHighlight, setVenueHighlight] = useState<{ query: string; index: number }>({
        query: '',
        index: -1,
    });
    const [isCreatingVenue, setIsCreatingVenue] = useState(false);
    const [pendingVenueName, setPendingVenueName] = useState('');

    // Artist autocomplete & New Artist sub-pane state
    const [artistQuery, setArtistQuery] = useState('');
    const [isArtistDropdownOpen, setIsArtistDropdownOpen] = useState(false);
    const [isArtistComposing, setIsArtistComposing] = useState(false);
    const [artistHighlight, setArtistHighlight] = useState<{ query: string; index: number }>({
        query: '',
        index: -1,
    });
    const [isCreatingArtist, setIsCreatingArtist] = useState(false);
    const [pendingArtistName, setPendingArtistName] = useState('');

    const venueContainerRef = useRef<HTMLDivElement>(null);
    const artistContainerRef = useRef<HTMLDivElement>(null);

    const [debouncedVenueQuery] = useDebounce(venueQuery.trim(), 300);
    const [debouncedArtistQuery] = useDebounce(artistQuery.trim(), 300);

    const serializedDraft = isEditMode
        ? null
        : JSON.stringify({
            title,
            eventType,
            category,
            date,
            endDate,
            doorsOpen,
            startTime,
            endTime,
            venueId,
            venueQuery,
            selectedVenue,
            selectedArtists,
            links,
        } satisfies EventFormDraft);

    // Persist draft to browser sessionStorage whenever form state changes (only in new event mode)
    useSessionStorageSync(EVENT_FORM_DRAFT_KEY, serializedDraft);

    const clearEventFormDraft = () => {
        try {
            sessionStorage.removeItem(EVENT_FORM_DRAFT_KEY);
        } catch {
            // Ignore storage errors
        }
    };

    // 1. Venue Autocomplete Query
    const shouldSearchVenues =
        isVenueDropdownOpen &&
        !isVenueComposing &&
        debouncedVenueQuery.length >= 1 &&
        (!selectedVenue || selectedVenue.officialName !== venueQuery);

    const {
        data: rawVenueResults,
        isFetching: isSearchingVenues,
        isError: isVenueSearchError,
        refetch: refetchVenueSearch,
    } = useGetVenuesSearch(
        { query: debouncedVenueQuery, limit: 10 },
        {
            query: {
                enabled: shouldSearchVenues,
                staleTime: 5 * 60 * 1000,
                gcTime: 10 * 60 * 1000,
            },
        }
    );
    const venueResults: VenueSummary[] =
        !isVenueSearchError && Array.isArray(rawVenueResults) ? rawVenueResults : [];

    const trimmedVenueQuery = venueQuery.trim();
    const isVenueDebounceSynced = trimmedVenueQuery === debouncedVenueQuery;
    const normalizedDebouncedVenueQuery = normalizeVenueName(debouncedVenueQuery);
    const hasExactVenueMatch =
        normalizedDebouncedVenueQuery.length > 0 &&
        (venueResults || []).some(
            (venue) => normalizeVenueName(venue?.officialName ?? '') === normalizedDebouncedVenueQuery
        );
    const showAddVenueOption =
        shouldSearchVenues &&
        isVenueDebounceSynced &&
        !isSearchingVenues &&
        !isVenueSearchError &&
        !hasExactVenueMatch;
    const totalVenueDropdownOptions = venueResults.length + (showAddVenueOption ? 1 : 0);

    // 2. Artist Autocomplete Query
    const shouldSearchArtists =
        isArtistDropdownOpen &&
        !isArtistComposing &&
        debouncedArtistQuery.length >= 1;

    const {
        data: rawArtistResults,
        isFetching: isSearchingArtists,
        isError: isArtistSearchError,
        refetch: refetchArtistSearch,
    } = useGetArtists(
        { query: debouncedArtistQuery, limit: 10 },
        {
            query: {
                enabled: shouldSearchArtists,
                staleTime: 5 * 60 * 1000,
                gcTime: 10 * 60 * 1000,
            },
        }
    );
    const artistResults: ArtistSummary[] =
        !isArtistSearchError && Array.isArray(rawArtistResults) ? rawArtistResults : [];

    const hasExactArtistMatch = (artistResults || []).some(
        (artist) => (artist?.officialName ?? '').trim().toLowerCase() === debouncedArtistQuery.toLowerCase()
    );
    const showAddArtistOption = shouldSearchArtists && !isSearchingArtists && !hasExactArtistMatch;
    const totalArtistDropdownOptions = artistResults.length + (showAddArtistOption ? 1 : 0);

    const venueHighlightedIndex =
        venueHighlight.query === debouncedVenueQuery &&
            venueHighlight.index >= 0 &&
            venueHighlight.index < totalVenueDropdownOptions
            ? venueHighlight.index
            : -1;

    const artistHighlightedIndex =
        artistHighlight.query === debouncedArtistQuery &&
            artistHighlight.index >= 0 &&
            artistHighlight.index < totalArtistDropdownOptions
            ? artistHighlight.index
            : -1;

    useClickOutside(venueContainerRef, () => setIsVenueDropdownOpen(false));
    useClickOutside(artistContainerRef, () => setIsArtistDropdownOpen(false));

    // Venue handlers
    const handleVenueInputChange = (value: string) => {
        setVenueQuery(value);
        setIsVenueDropdownOpen(true);
        setVenueHighlight({ query: '', index: -1 });
        if (selectedVenue && value !== selectedVenue.officialName) {
            setSelectedVenue(null);
            setVenueId('');
        }
    };

    const handleSelectVenue = (venue: VenueSummary) => {
        if (!venue.id) return;
        setSelectedVenue(venue);
        setVenueId(venue.id);
        setVenueQuery(venue.officialName || '');
        setIsVenueDropdownOpen(false);
        setVenueHighlight({ query: '', index: -1 });
    };

    const handleClearVenue = () => {
        setSelectedVenue(null);
        setVenueId('');
        setVenueQuery('');
        setIsVenueDropdownOpen(false);
        setVenueHighlight({ query: '', index: -1 });
    };

    const handleOpenCreateVenuePane = () => {
        const trimmed = venueQuery.trim();
        setPendingVenueName(trimmed);
        setIsVenueDropdownOpen(false);
        setIsCreatingVenue(true);
    };

    const handleVenueCreated = (created: Venue | VenueSummary) => {
        if (created.id) {
            const officialName = created.officialName ?? '';
            const summary: VenueSummary = {
                id: created.id,
                officialName,
                address: created.address,
                latitude: created.latitude,
                longitude: created.longitude,
                status: created.status,
            };
            setSelectedVenue(summary);
            setVenueId(created.id);
            setVenueQuery(officialName);
        }
        setIsCreatingVenue(false);
    };

    const handleVenueKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
        if (isVenueComposing || e.nativeEvent.isComposing || e.keyCode === 229) {
            return;
        }
        if (!isVenueDropdownOpen || totalVenueDropdownOptions === 0) {
            if (e.key === 'Escape') {
                setIsVenueDropdownOpen(false);
            }
            return;
        }

        if (e.key === 'ArrowDown') {
            e.preventDefault();
            setVenueHighlight({
                query: debouncedVenueQuery,
                index: venueHighlightedIndex < totalVenueDropdownOptions - 1 ? venueHighlightedIndex + 1 : 0,
            });
        } else if (e.key === 'ArrowUp') {
            e.preventDefault();
            setVenueHighlight({
                query: debouncedVenueQuery,
                index: venueHighlightedIndex > 0 ? venueHighlightedIndex - 1 : totalVenueDropdownOptions - 1,
            });
        } else if (e.key === 'Enter' && venueHighlightedIndex >= 0 && venueHighlightedIndex < totalVenueDropdownOptions) {
            e.preventDefault();
            if (venueHighlightedIndex < venueResults.length) {
                handleSelectVenue(venueResults[venueHighlightedIndex]);
            } else if (showAddVenueOption) {
                handleOpenCreateVenuePane();
            }
        } else if (e.key === 'Escape') {
            setIsVenueDropdownOpen(false);
        }
    };

    // Artist handlers
    const handleArtistInputChange = (value: string) => {
        setArtistQuery(value);
        setIsArtistDropdownOpen(true);
        setArtistHighlight({ query: '', index: -1 });
    };

    const handleSelectArtist = (artist: ArtistSummary) => {
        if (!artist.id) return;
        const safeSelected = Array.isArray(selectedArtists) ? selectedArtists : [];
        if (!safeSelected.some((a) => a.id === artist.id)) {
            setSelectedArtists([...safeSelected, artist]);
        }
        setArtistQuery('');
        setIsArtistDropdownOpen(false);
        setArtistHighlight({ query: '', index: -1 });
    };

    const handleRemoveArtist = (artistId?: string) => {
        if (!artistId) return;
        setSelectedArtists((prev) => (Array.isArray(prev) ? prev.filter((a) => a.id !== artistId) : []));
    };

    const handleOpenCreateArtistPane = () => {
        const trimmed = artistQuery.trim();
        setPendingArtistName(trimmed);
        setIsArtistDropdownOpen(false);
        setIsCreatingArtist(true);
    };

    const handleArtistCreated = (created: Artist) => {
        if (created.id) {
            const summary: ArtistSummary = {
                id: created.id,
                officialName: created.officialName,
                hiragana: created.hiragana,
                disambiguation: created.disambiguation,
                status: created.status,
            };
            setSelectedArtists((prev) => {
                const safePrev = Array.isArray(prev) ? prev : [];
                return safePrev.some((a) => a.id === summary.id) ? safePrev : [...safePrev, summary];
            });
        }
        setArtistQuery('');
        setIsCreatingArtist(false);
    };

    const handleArtistKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
        if (!isArtistDropdownOpen || totalArtistDropdownOptions === 0) {
            if (e.key === 'Escape') {
                setIsArtistDropdownOpen(false);
            }
            return;
        }

        if (e.key === 'ArrowDown') {
            e.preventDefault();
            setArtistHighlight({
                query: debouncedArtistQuery,
                index: artistHighlightedIndex < totalArtistDropdownOptions - 1 ? artistHighlightedIndex + 1 : 0,
            });
        } else if (e.key === 'ArrowUp') {
            e.preventDefault();
            setArtistHighlight({
                query: debouncedArtistQuery,
                index: artistHighlightedIndex > 0 ? artistHighlightedIndex - 1 : totalArtistDropdownOptions - 1,
            });
        } else if (e.key === 'Enter' && artistHighlightedIndex >= 0 && artistHighlightedIndex < totalArtistDropdownOptions) {
            e.preventDefault();
            if (artistHighlightedIndex < artistResults.length) {
                handleSelectArtist(artistResults[artistHighlightedIndex]);
            } else if (showAddArtistOption) {
                handleOpenCreateArtistPane();
            }
        } else if (e.key === 'Escape') {
            setIsArtistDropdownOpen(false);
        }
    };

    const { mutateAsync: createEvent, isPending: isCreating } = usePostEvents();
    const { mutateAsync: updateEvent, isPending: isUpdating } = usePutEventsEventId();
    const { mutateAsync: createModRequest, isPending: isCreatingModRequest } = useCreateModificationRequest();
    const isPending = isCreating || isUpdating || isCreatingModRequest || isDeleting;

    const effectiveStatus = eventDetail?.status ?? editingEvent?.status;
    const effectiveAuthorId = eventDetail?.authorId ?? editingEvent?.authorId;
    const isModificationRequestMode = Boolean(
        isEditMode && effectiveStatus === 'APPROVED' && user?.role !== 'ADMIN'
    );
    const canDeleteInForm = Boolean(
        isEditMode &&
        editingEvent?.id &&
        onDelete &&
        (user?.role === 'ADMIN' ||
            (effectiveStatus === 'PENDING' && user?.id && effectiveAuthorId === user.id))
    );

    const handleSubmit = async (e: React.FormEvent) => {
        e.preventDefault();

        if (!title.trim() || !date || !venueId) {
            toast.error(t('event.createMissingFields', 'Title, Date, and Venue are required.'));
            return;
        }

        if (isPeriod && (!endDate || endDate < date)) {
            toast.error(t('event.periodInvalidRange', 'End date must be on or after the start date.'));
            return;
        }

        const toDateTime = (time: string) => new Date(`${date}T${time}:00`).toISOString();
        const openingDateObj = !isPeriod && doorsOpen ? new Date(`${date}T${doorsOpen}:00`) : null;
        const startDateObj = startTime ? new Date(`${date}T${startTime}:00`) : null;
        const endDateObj = endTime ? new Date(`${isPeriod ? endDate : date}T${endTime}:00`) : null;
        if (isPeriod) {
            if (startDateObj && endDateObj && endDateObj <= startDateObj) {
                toast.error(t('event.periodInvalidHours', 'Closing time must be after opening time.'));
                return;
            }
        } else if (endDateObj) {
            if (startDateObj && endDateObj < startDateObj) {
                endDateObj.setDate(endDateObj.getDate() + 1);
            } else if (!startDateObj && openingDateObj && endDateObj < openingDateObj) {
                endDateObj.setDate(endDateObj.getDate() + 1);
            }
        }
        const artistIds = selectedArtists.map((a) => a.id).filter((id): id is string => Boolean(id));

        const payload: EventInput = {
            title: title.trim(),
            venueId,
            eventType,
            category,
            date,
            endDate: isPeriod ? endDate : undefined,
            artistIds: artistIds.length > 0 ? artistIds : undefined,
            openingTime: openingDateObj ? toDateTime(doorsOpen) : undefined,
            startTime: startDateObj ? startDateObj.toISOString() : undefined,
            endTime: endDateObj ? endDateObj.toISOString() : undefined,
            relatedLinks: links.filter((l) => l.trim() !== ''),
        };

        const editEventId = editingEvent?.id;
        const submitMode =
            isEditMode && editEventId && isModificationRequestMode
                ? 'modRequest'
                : isEditMode && editEventId
                    ? 'update'
                    : 'create';

        let proposedData: Record<string, unknown> | null = null;
        if (submitMode === 'modRequest' && editingEvent) {
            proposedData = buildEventModificationProposedData({
                editingEvent,
                eventDetail,
                title,
                category,
                isPeriod,
                date,
                endDate,
                doorsOpen,
                startTime,
                endTime,
                venueId,
                venueQuery,
                selectedVenue,
                selectedArtists,
                artistIds,
                links,
            });
            if (Object.keys(proposedData).length === 0) {
                toast.info(t('modRequest.noChanges', 'No changes detected.'));
                return;
            }
        }

        const failMessage =
            submitMode === 'modRequest'
                ? t('modRequest.actionFailed', 'Failed to process request.')
                : submitMode === 'update'
                    ? t('event.updateFail', 'Failed to update event.')
                    : t('event.createFail', 'Failed to register event.');

        const fallbackLat = selectedVenue?.latitude;
        const fallbackLng = selectedVenue?.longitude;

        if (submitMode === 'modRequest' && editEventId && editingEvent && proposedData) {
            try {
                await createModRequest({
                    data: {
                        entityType: 'EVENT',
                        entityId: editEventId,
                        proposedData,
                    },
                });
                await Promise.all([
                    queryClient.invalidateQueries({
                        queryKey: getListModificationRequestsQueryKey({
                            entityType: 'EVENT',
                            entityId: editEventId,
                            status: 'PENDING',
                        }),
                    }),
                    queryClient.invalidateQueries({
                        queryKey: getGetEventsEventIdQueryKey(editEventId),
                    }),
                ]);
                toast.success(t('modRequest.created', 'Modification request submitted.'));
                useEventStore.getState().selectEvent(editingEvent);
                onClose();
            } catch (error: unknown) {
                toast.apiError(error, failMessage);
            }
            return;
        }

        if (submitMode === 'update' && editEventId) {
            try {
                const updated = await updateEvent({ eventId: editEventId, data: payload });
                const coords = resolveEventCoords(updated, fallbackLat, fallbackLng);
                toast.success(t('event.updateSuccess', 'Event successfully updated.'));
                useEventStore.getState().clearViewportSuperset();
                if (onCreated) {
                    onCreated({ date, lat: coords.lat, lng: coords.lng });
                }
                await Promise.all([
                    queryClient.invalidateQueries({ queryKey: getGetEventsQueryKey() }),
                    queryClient.invalidateQueries({ queryKey: getGetEventsEventIdQueryKey(editEventId) }),
                    queryClient.invalidateQueries({ queryKey: getGetUsersMeFollowingArtistsEventsQueryKey() }),
                ]);
                onClose();
            } catch (error: unknown) {
                toast.apiError(error, failMessage);
            }
            return;
        }

        try {
            const created = await createEvent({ data: payload });
            const coords = resolveEventCoords(created, fallbackLat, fallbackLng);
            clearEventFormDraft();
            toast.success(t('event.createSuccess', 'Event successfully registered.'));
            useEventStore.getState().clearViewportSuperset();
            if (onCreated) {
                onCreated({ date, lat: coords.lat, lng: coords.lng });
            }
            await Promise.all([
                queryClient.invalidateQueries({ queryKey: getGetEventsQueryKey() }),
                queryClient.invalidateQueries({ queryKey: getGetUsersMeFollowingArtistsEventsQueryKey() }),
            ]);
            onClose();
        } catch (error: unknown) {
            toast.apiError(error, failMessage);
        }
    };

    // 좌측 사이드바에서 '신규 회장 등록' 폼으로 전환된 경우
    if (isCreatingVenue) {
        return (
            <VenueFormPane
                initialName={pendingVenueName}
                onBack={() => setIsCreatingVenue(false)}
                onCreated={handleVenueCreated}
            />
        );
    }

    // 좌측 사이드바에서 '신규 출연자 등록' 폼으로 전환된 경우
    if (isCreatingArtist) {
        return (
            <ArtistFormPane
                initialName={pendingArtistName}
                onBack={() => setIsCreatingArtist(false)}
                onCreated={handleArtistCreated}
            />
        );
    }

    return (
        <div className="w-full flex-1 min-h-0 flex flex-col animate-in fade-in slide-in-from-left-4 duration-300 overflow-hidden">
            {/* Header (좌측 상단 뒤로가기 버튼) */}
            <div className="flex items-center gap-2 px-3.5 py-2 border-b border-border/50 shrink-0">
                <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    onClick={onClose}
                    className="rounded-full w-7 h-7 hover:bg-muted shrink-0"
                    disabled={isPending}
                    title={t('buttons.back', 'Back')}
                    aria-label={t('buttons.back', 'Back')}
                >
                    <ArrowLeft className="w-4 h-4 text-foreground" />
                </Button>
                <h2 className="font-bold text-sm text-primary truncate flex-1 min-w-0">
                    {isModificationRequestMode
                        ? t('modRequest.proposeEditTitle', 'Propose Official Data Edit')
                        : isEditMode
                            ? t('event.editTitle', 'Edit Event')
                            : t('buttons.newEvent', 'New Event')}
                </h2>
                {isEditMode && isLoadingEventDetail && (
                    <Loader2 className="w-4 h-4 animate-spin text-muted-foreground shrink-0" />
                )}
                {canDeleteInForm && (
                    <Button
                        type="button"
                        variant="ghost"
                        size="icon"
                        onClick={onDelete}
                        disabled={isPending}
                        className="rounded-full w-7 h-7 hover:bg-destructive/10 text-muted-foreground hover:text-destructive shrink-0"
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

            <ScrollArea className="flex-1 min-h-0">
                <form onSubmit={handleSubmit} className="flex flex-col gap-4 p-3 px-4 w-full min-w-0">
                    {isModificationRequestMode && (
                        <div className="rounded-md border border-primary/25 bg-primary/5 px-2.5 py-2 text-[11px] text-foreground/90 break-words">
                            {t(
                                'modRequest.officialEditNotice',
                                'Each modified field of official data is submitted as an individual modification request and applied immediately once its trust score reaches the required score (+5 to +10, depending on the data\'s credit score).'
                            )}
                        </div>
                    )}
                    {/* Event Form */}
                    <div className="flex flex-col gap-3">
                        <div className="space-y-1">
                            <Label className="text-xs font-bold text-muted-foreground">{t('event.fields.eventType', 'Event Type')}</Label>
                            <div role="radiogroup" aria-label={t('event.fields.eventType', 'Event Type')} className="grid grid-cols-2 gap-2">
                                {(['SINGLE', 'PERIOD'] as const).map((type) => (
                                    <Button
                                        key={type}
                                        type="button"
                                        role="radio"
                                        aria-checked={eventType === type}
                                        variant={eventType === type ? 'default' : 'outline'}
                                        className="h-auto min-h-8 min-w-0 whitespace-normal break-keep px-2 py-1 text-xs leading-tight"
                                        onClick={() => setEventType(type)}
                                        disabled={isPending || isEditMode}
                                    >
                                        {type === 'SINGLE'
                                            ? t('event.fields.eventTypeSingle', 'Single (Live, etc.)')
                                            : t('event.fields.eventTypePeriod', 'Period (Exhibition, Pop-up, etc.)')}
                                    </Button>
                                ))}
                            </div>
                        </div>

                        <div className="space-y-1">
                            <Label className="text-xs font-bold text-muted-foreground">{t('event.fields.category', 'Category')}</Label>
                            <div role="radiogroup" aria-label={t('event.fields.category', 'Category')} className="flex flex-wrap gap-1.5">
                                {EVENT_CATEGORIES.map((c) => (
                                    <Button
                                        key={c}
                                        type="button"
                                        role="radio"
                                        aria-checked={category === c}
                                        variant={category === c ? 'default' : 'outline'}
                                        className="h-7 px-2.5 text-xs"
                                        onClick={() => setCategory(c)}
                                        disabled={isPending}
                                    >
                                        {t(`event.categories.${c}`, c)}
                                    </Button>
                                ))}
                            </div>
                        </div>

                        <div className="space-y-1">
                            <Label htmlFor="title" className="text-xs font-bold text-muted-foreground">{t('event.fields.title', 'Title')}</Label>
                            <Input id="title" value={title} onChange={(e) => setTitle(e.target.value)} placeholder={t('event.fields.titlePlaceholder', 'Event Title')} className="h-8 text-xs bg-background border-input" disabled={isPending} />
                        </div>

                        <div className="space-y-1">
                            <Label htmlFor="date" className="text-xs font-bold text-muted-foreground">
                                {isPeriod ? t('event.fields.startDate', 'Start Date') : t('event.fields.date', 'Date')}
                            </Label>
                            <Popover>
                                <PopoverTrigger asChild>
                                    <Button
                                        id="date"
                                        variant={"outline"}
                                        className={cn(
                                            "w-full min-w-0 justify-start text-left font-normal h-8 text-xs bg-background border-input",
                                            !date && "text-muted-foreground"
                                        )}
                                        disabled={isPending}
                                    >
                                        <CalendarIcon className="mr-2 h-3.5 w-3.5 shrink-0" />
                                        <span className="truncate">
                                            {date ? format(parseISO(date), 'yyyy-MM-dd') : t('event.fields.date', 'Date')}
                                        </span>
                                    </Button>
                                </PopoverTrigger>
                                <PopoverContent className="w-auto p-0 bg-card border-border" align="start">
                                    <Calendar
                                        mode="single"
                                        selected={date ? parseISO(date) : undefined}
                                        onSelect={(d: any) => setDate(d ? format(d, 'yyyy-MM-dd') : '')}
                                    />
                                </PopoverContent>
                            </Popover>
                        </div>

                        {isPeriod && (
                            <div className="space-y-1">
                                <Label htmlFor="endDate" className="text-xs font-bold text-muted-foreground">{t('event.fields.endDate', 'End Date')}</Label>
                                <Popover>
                                    <PopoverTrigger asChild>
                                        <Button
                                            id="endDate"
                                            variant={"outline"}
                                            className={cn(
                                                "w-full min-w-0 justify-start text-left font-normal h-8 text-xs bg-background border-input",
                                                !endDate && "text-muted-foreground"
                                            )}
                                            disabled={isPending}
                                        >
                                            <CalendarIcon className="mr-2 h-3.5 w-3.5 shrink-0" />
                                            <span className="truncate">
                                                {endDate ? format(parseISO(endDate), 'yyyy-MM-dd') : t('event.fields.endDate', 'End Date')}
                                            </span>
                                        </Button>
                                    </PopoverTrigger>
                                    <PopoverContent className="w-auto p-0 bg-card border-border" align="start">
                                        <Calendar
                                            mode="single"
                                            selected={endDate ? parseISO(endDate) : undefined}
                                            defaultMonth={endDate ? parseISO(endDate) : date ? parseISO(date) : undefined}
                                            disabled={date ? { before: parseISO(date) } : undefined}
                                            onSelect={(d: any) => setEndDate(d ? format(d, 'yyyy-MM-dd') : '')}
                                        />
                                    </PopoverContent>
                                </Popover>
                            </div>
                        )}

                        <div className={cn("grid gap-2", isPeriod ? "grid-cols-2" : "grid-cols-3")}>
                            {!isPeriod && (
                                <div className="space-y-1 min-w-0">
                                    <Label htmlFor="doorsOpen" className="block truncate text-xs font-bold text-muted-foreground">{t('event.fields.doorsOpen', 'Doors Open')}</Label>
                                    <TimeSelect id="doorsOpen" value={doorsOpen} onChange={setDoorsOpen} className="h-8 text-xs px-2" disabled={isPending} />
                                </div>
                            )}
                            <div className="space-y-1 min-w-0">
                                <Label htmlFor="startTime" className="block truncate text-xs font-bold text-muted-foreground">
                                    {isPeriod ? t('event.fields.openTime', 'Opening Time') : t('event.fields.startTime', 'Start Time')}
                                </Label>
                                <TimeSelect id="startTime" value={startTime} onChange={setStartTime} className="h-8 text-xs px-2" disabled={isPending} />
                            </div>
                            <div className="space-y-1 min-w-0">
                                <Label htmlFor="endTime" className="block truncate text-xs font-bold text-muted-foreground">
                                    {isPeriod ? t('event.fields.closeTime', 'Closing Time') : t('event.fields.endTime', 'End Time')}
                                </Label>
                                <TimeSelect id="endTime" value={endTime} onChange={setEndTime} className="h-8 text-xs px-2" disabled={isPending} />
                            </div>
                        </div>

                        {/* 회장 자동완성 입력 박스 */}
                        <div className="space-y-1 relative" ref={venueContainerRef}>
                            <Label htmlFor="venue" className="text-xs font-bold text-muted-foreground">
                                {t('event.fields.venue', 'Venue')}
                            </Label>
                            <div className="relative">
                                <MapPin className="absolute left-2.5 top-1/2 -translate-y-1/2 w-3.5 h-3.5 text-muted-foreground pointer-events-none" />
                                <Input
                                    id="venue"
                                    value={venueQuery}
                                    onChange={(e) => handleVenueInputChange(e.target.value)}
                                    onFocus={() => {
                                        if (venueQuery.trim().length >= 1 && !selectedVenue) {
                                            setIsVenueDropdownOpen(true);
                                        }
                                    }}
                                    onCompositionStart={() => setIsVenueComposing(true)}
                                    onCompositionEnd={(e) => {
                                        setIsVenueComposing(false);
                                        handleVenueInputChange(e.currentTarget.value);
                                    }}
                                    onBlur={() => setIsVenueComposing(false)}
                                    onKeyDown={handleVenueKeyDown}
                                    placeholder={t('event.fields.venuePlaceholder', 'Search venue name...')}
                                    autoComplete="off"
                                    className={cn(
                                        "h-8 text-xs pl-8 pr-8 bg-background border-input",
                                        selectedVenue && "border-primary/60 bg-primary/5"
                                    )}
                                    disabled={isPending}
                                />
                                {isSearchingVenues ? (
                                    <Loader2 className="absolute right-2.5 top-1/2 -translate-y-1/2 w-3.5 h-3.5 animate-spin text-muted-foreground" />
                                ) : selectedVenue ? (
                                    <button
                                        type="button"
                                        onClick={handleClearVenue}
                                        className="absolute right-2 top-1/2 -translate-y-1/2 p-0.5 rounded-sm text-muted-foreground hover:text-foreground"
                                        disabled={isPending}
                                        aria-label={t('buttons.cancel', 'Cancel')}
                                    >
                                        <X className="w-3.5 h-3.5" />
                                    </button>
                                ) : null}
                            </div>

                            {shouldSearchVenues && (venueResults.length > 0 || showAddVenueOption || isVenueSearchError) && (
                                <div className="absolute left-0 right-0 top-full mt-1 z-50 rounded-md border border-border bg-popover text-popover-foreground shadow-md max-h-52 overflow-y-auto">
                                    {/* 검색 에러 안내 vs 미등록(검색 결과 0건) 안내 */}
                                    {!isSearchingVenues && isVenueSearchError ? (
                                        <div className="px-2.5 py-2 text-xs text-destructive flex items-center justify-between gap-2 border-b border-border/50 bg-destructive/5">
                                            <span className="min-w-0 break-words">
                                                {t('event.fields.venueSearchError', 'Failed to load venue search results.')}
                                            </span>
                                            <button
                                                type="button"
                                                onClick={() => refetchVenueSearch()}
                                                className="shrink-0 underline font-semibold hover:opacity-80"
                                            >
                                                {t('buttons.retry', 'Retry')}
                                            </button>
                                        </div>
                                    ) : !isSearchingVenues && isVenueDebounceSynced && venueResults.length === 0 ? (
                                        <div className="px-2.5 py-1.5 text-[11px] text-muted-foreground border-b border-border/50">
                                            {t('event.fields.venueNoResults', 'No matching registered venues found. You can add a new one below.')}
                                        </div>
                                    ) : null}

                                    {/* 자동완성 회장 목록 */}
                                    {venueResults.map((venue, idx) => (
                                        <button
                                            key={venue.id}
                                            type="button"
                                            onClick={() => handleSelectVenue(venue)}
                                            onMouseEnter={() =>
                                                setVenueHighlight({ query: debouncedVenueQuery, index: idx })
                                            }
                                            className={cn(
                                                "w-full text-left px-2.5 py-1.5 text-xs flex items-start justify-between gap-2 border-b border-border/50 last:border-0 transition-colors",
                                                venueHighlightedIndex === idx ? "bg-accent text-accent-foreground" : "hover:bg-muted/60"
                                            )}
                                        >
                                            <div className="min-w-0 flex-1">
                                                <div className="font-medium truncate">
                                                    {venue.officialName}
                                                    {venue.englishName && venue.englishName !== venue.officialName && (
                                                        <span className="ml-1.5 font-normal text-muted-foreground">{venue.englishName}</span>
                                                    )}
                                                </div>
                                                {venue.address && (
                                                    <div className="text-[10px] text-muted-foreground truncate">
                                                        {venue.address}
                                                    </div>
                                                )}
                                            </div>
                                            {venueId === venue.id && (
                                                <Check className="w-3.5 h-3.5 text-primary shrink-0 mt-0.5" />
                                            )}
                                        </button>
                                    ))}

                                    {/* 존재하지 않는 회장일 때 자동완성 목록 제일 아래에 표시되는 '회장 추가' 버튼 */}
                                    {showAddVenueOption && (
                                        <button
                                            type="button"
                                            onClick={handleOpenCreateVenuePane}
                                            onMouseEnter={() =>
                                                setVenueHighlight({
                                                    query: debouncedVenueQuery,
                                                    index: venueResults.length,
                                                })
                                            }
                                            className={cn(
                                                "w-full text-left px-2.5 py-2 text-xs font-semibold text-primary flex items-center gap-1.5 transition-colors border-t border-border/60 bg-primary/5",
                                                venueHighlightedIndex === venueResults.length
                                                    ? "bg-primary/15 text-primary"
                                                    : "hover:bg-primary/10"
                                            )}
                                        >
                                            <Plus className="w-3.5 h-3.5 shrink-0" />
                                            <span className="truncate min-w-0">
                                                "{debouncedVenueQuery}" {t('event.fields.addVenue', 'Add Venue')}
                                            </span>
                                        </button>
                                    )}
                                </div>
                            )}
                        </div>

                        {/* 출연자 자동완성 입력 박스 */}
                        <div className="space-y-1.5 relative" ref={artistContainerRef}>
                            <Label htmlFor="artists" className="text-xs font-bold text-muted-foreground">
                                {t('event.fields.artists', 'Performers')}
                            </Label>

                            {selectedArtists.length > 0 && (
                                <div className="flex flex-wrap gap-1.5 pb-0.5 min-w-0">
                                    {selectedArtists.map((artist) => (
                                        <span
                                            key={artist.id}
                                            className="inline-flex items-center gap-1 max-w-full min-w-0 bg-primary/10 text-primary border border-primary/20 px-2 py-0.5 rounded-full text-xs font-medium"
                                        >
                                            <Mic2 className="w-3 h-3 shrink-0 opacity-75" />
                                            <span className="truncate min-w-0">
                                                {artist.officialName}
                                                {artist.disambiguation ? ` (${artist.disambiguation})` : ''}
                                            </span>
                                            <button
                                                type="button"
                                                onClick={() => handleRemoveArtist(artist.id)}
                                                disabled={isPending}
                                                className="ml-0.5 shrink-0 rounded-full p-0.5 hover:bg-primary/20 transition-colors"
                                                aria-label={t('buttons.delete', 'Delete')}
                                            >
                                                <X className="w-2.5 h-2.5" />
                                            </button>
                                        </span>
                                    ))}
                                </div>
                            )}

                            <div className="relative">
                                <Mic2 className="absolute left-2.5 top-1/2 -translate-y-1/2 w-3.5 h-3.5 text-muted-foreground pointer-events-none" />
                                <Input
                                    id="artists"
                                    value={artistQuery}
                                    onChange={(e) => handleArtistInputChange(e.target.value)}
                                    onFocus={() => {
                                        if (artistQuery.trim().length >= 1) {
                                            setIsArtistDropdownOpen(true);
                                        }
                                    }}
                                    onCompositionStart={() => setIsArtistComposing(true)}
                                    onCompositionEnd={() => setIsArtistComposing(false)}
                                    onKeyDown={handleArtistKeyDown}
                                    placeholder={t('event.fields.artistsPlaceholder', 'Search performer name...')}
                                    autoComplete="off"
                                    className="h-8 text-xs pl-8 pr-8 bg-background border-input"
                                    disabled={isPending}
                                />
                                {isSearchingArtists && (
                                    <Loader2 className="absolute right-2.5 top-1/2 -translate-y-1/2 w-3.5 h-3.5 animate-spin text-muted-foreground" />
                                )}
                            </div>

                            {shouldSearchArtists && (artistResults.length > 0 || showAddArtistOption || isArtistSearchError) && (
                                <div className="absolute left-0 right-0 top-full mt-1 z-50 rounded-md border border-border bg-popover text-popover-foreground shadow-md max-h-52 overflow-y-auto">
                                    {/* 검색 에러 안내 vs 미등록(검색 결과 0건) 안내 */}
                                    {!isSearchingArtists && isArtistSearchError ? (
                                        <div className="px-2.5 py-2 text-xs text-destructive flex items-center justify-between gap-2 border-b border-border/50 bg-destructive/5">
                                            <span className="min-w-0 break-words">
                                                {t('event.fields.artistSearchError', 'Failed to load performer search results.')}
                                            </span>
                                            <button
                                                type="button"
                                                onClick={() => refetchArtistSearch()}
                                                className="shrink-0 underline font-semibold hover:opacity-80"
                                            >
                                                {t('buttons.retry', 'Retry')}
                                            </button>
                                        </div>
                                    ) : !isSearchingArtists && artistResults.length === 0 ? (
                                        <div className="px-2.5 py-1.5 text-[11px] text-muted-foreground border-b border-border/50">
                                            {t('event.fields.artistNoResults', 'No matching registered performers found. You can add a new one below.')}
                                        </div>
                                    ) : null}

                                    {/* 자동완성 출연자 목록 */}
                                    {artistResults.map((artist, idx) => {
                                        const isAlreadyAdded = Array.isArray(selectedArtists) && selectedArtists.some((a) => a.id === artist.id);
                                        return (
                                            <button
                                                key={artist.id}
                                                type="button"
                                                onClick={() => handleSelectArtist(artist)}
                                                onMouseEnter={() =>
                                                    setArtistHighlight({ query: debouncedArtistQuery, index: idx })
                                                }
                                                className={cn(
                                                    "w-full text-left px-2.5 py-1.5 text-xs flex items-center justify-between gap-2 border-b border-border/50 last:border-0 transition-colors",
                                                    artistHighlightedIndex === idx ? "bg-accent text-accent-foreground" : "hover:bg-muted/60"
                                                )}
                                            >
                                                <div className="min-w-0 flex-1">
                                                    <div className="flex items-center gap-1.5 min-w-0">
                                                        <span className="font-medium truncate">{artist.officialName}</span>
                                                        {artist.disambiguation && (
                                                            <span className="text-[10px] px-1.5 py-0.2 rounded bg-muted text-muted-foreground truncate max-w-[120px]">
                                                                {artist.disambiguation}
                                                            </span>
                                                        )}
                                                    </div>
                                                    {artist.hiragana && (
                                                        <div className="text-[10px] text-muted-foreground truncate">
                                                            {artist.hiragana}
                                                        </div>
                                                    )}
                                                </div>
                                                {isAlreadyAdded && (
                                                    <Check className="w-3.5 h-3.5 text-primary shrink-0" />
                                                )}
                                            </button>
                                        );
                                    })}

                                    {/* 존재하지 않는 출연자일 때 자동완성 목록 제일 아래에 표시되는 '출연자 추가' 버튼 */}
                                    {showAddArtistOption && (
                                        <button
                                            type="button"
                                            onClick={handleOpenCreateArtistPane}
                                            onMouseEnter={() =>
                                                setArtistHighlight({
                                                    query: debouncedArtistQuery,
                                                    index: artistResults.length,
                                                })
                                            }
                                            className={cn(
                                                "w-full text-left px-2.5 py-2 text-xs font-semibold text-primary flex items-center gap-1.5 transition-colors border-t border-border/60 bg-primary/5",
                                                artistHighlightedIndex === artistResults.length
                                                    ? "bg-primary/15 text-primary"
                                                    : "hover:bg-primary/10"
                                            )}
                                        >
                                            <Plus className="w-3.5 h-3.5 shrink-0" />
                                            <span className="truncate min-w-0">
                                                "{debouncedArtistQuery}" {t('event.fields.addArtist', 'Add Performer')}
                                            </span>
                                        </button>
                                    )}
                                </div>
                            )}
                        </div>

                        <RelatedLinksInput
                            label={t('event.fields.relatedLinks', 'Related Links')}
                            links={links}
                            onChange={setLinks}
                            disabled={isPending}
                        />
                    </div>

                    <Button type="submit" disabled={isPending || (isEditMode && isLoadingEventDetail)} className="w-full font-bold shadow-sm h-9 bg-primary text-primary-foreground hover:bg-primary/90 mt-2">
                        {isPending ? <Loader2 className="w-4 h-4 mr-2 animate-spin" /> : <Save className="w-4 h-4 mr-2" />}
                        {isModificationRequestMode
                            ? t('modRequest.submitButton', 'Submit Modification Requests')
                            : isEditMode
                                ? t('event.updateButton', t('buttons.update', 'Update'))
                                : t('buttons.register', 'Register')}
                    </Button>

                    <hr className="border-border my-2" />

                    {/* Threads Section (Disabled during creation) */}
                    <div className="flex flex-col h-[200px] opacity-50 pointer-events-none">
                        <h3 className="font-bold text-sm text-primary mb-2 flex items-center gap-2">
                            {t('event.threads.title', 'Threads')}
                            <span className="bg-primary/10 text-primary text-[10px] px-1.5 py-0.5 rounded-full">0</span>
                        </h3>
                        <div className="flex-1 rounded-md bg-muted/30 border border-border flex items-center justify-center">
                            <p className="text-xs text-muted-foreground text-center">
                                {t('event.threads.disabledDescription', 'You can write threads after registering the event.')}
                            </p>
                        </div>
                    </div>
                </form>
            </ScrollArea>
        </div>
    );
}
