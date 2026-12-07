import { useState, useRef } from 'react';
import { ArrowLeft, Save, Loader2, MapPin, Search } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useDebounce } from 'use-debounce';
import { Button } from '../ui/button';
import { Input } from '../ui/input';
import { Label } from '../ui/label';
import { ScrollArea } from '../ui/scroll-area';
import {
    getGetVenuesSearchQueryKey,
    useGetVenuesNearby,
    useGetVenuesSearch,
    usePostVenues,
} from '../../api/generated/venues/venues';
import { useEventStore, type VenueDraftLocation } from '../../store/useEventStore';
import { toast } from '../../store/useToastStore';
import { cn, normalizeVenueName } from '../../lib/utils';
import { RelatedLinksInput } from '../common/RelatedLinksInput';
import { useVenueLocationPickerMode } from '../../hooks/useVenueLocationPickerMode';
import { useClickOutside } from '../../hooks/useClickOutside';
import { searchPlaces, type PlaceSearchResult } from '../../lib/placeSearch';
import type { Venue, VenueInput, VenueSummary } from '../../api/generated/model';

// Prefix of the generated key: invalidates every /venues/search params combination.
const VENUE_SEARCH_QUERY_KEY_PREFIX = getGetVenuesSearchQueryKey({ query: '' }).slice(0, 1);

interface VenueFormPaneProps {
    initialName: string;
    onBack: () => void;
    onCreated: (venue: Venue | VenueSummary) => void;
}

interface VenueFormLocationHostProps extends VenueFormPaneProps {
    venueDraftLocation: VenueDraftLocation | null;
    setVenueDraftLocation: (location: VenueDraftLocation | null) => void;
}

interface VenueFormPaneContentProps extends VenueFormPaneProps {
    address: string;
    latitude: string;
    longitude: string;
    onAddressChange: (value: string) => void;
    onLatitudeChange: (value: string) => void;
    onLongitudeChange: (value: string) => void;
    onSelectDraftLocation: (nextDraft: VenueDraftLocation) => void;
}

export default function VenueFormPane(props: VenueFormPaneProps) {
    const setIsPickingVenueLocation = useEventStore((state) => state.setIsPickingVenueLocation);
    const venueDraftLocation = useEventStore((state) => state.venueDraftLocation);
    const setVenueDraftLocation = useEventStore((state) => state.setVenueDraftLocation);

    // 신규 회장 등록 폼이 열려 있는 동안 지도 클릭으로 좌표 선택 활성화
    useVenueLocationPickerMode(setIsPickingVenueLocation, setVenueDraftLocation);

    return (
        <VenueFormLocationHost
            {...props}
            venueDraftLocation={venueDraftLocation}
            setVenueDraftLocation={setVenueDraftLocation}
        />
    );
}

/**
 * 지도 선택 draft 위치 상태를 순수 useState로 관리하여
 * 외부 스토어(useSyncExternalStore) 훅과 렌더 중 상태 조정이 충돌하지 않도록 분리한다.
 */
function VenueFormLocationHost({
    venueDraftLocation,
    setVenueDraftLocation,
    ...props
}: VenueFormLocationHostProps) {
    const [address, setAddress] = useState(() => venueDraftLocation?.address ?? '');
    const [latitude, setLatitude] = useState(() =>
        venueDraftLocation ? String(venueDraftLocation.lat) : ''
    );
    const [longitude, setLongitude] = useState(() =>
        venueDraftLocation ? String(venueDraftLocation.lng) : ''
    );
    const [prevDraftLocation, setPrevDraftLocation] = useState(venueDraftLocation);

    // 지도에서 위치를 클릭했을 때 새 위치의 위도/경도/주소로 일관되게 교체
    if (venueDraftLocation !== prevDraftLocation) {
        setPrevDraftLocation(venueDraftLocation);
        if (venueDraftLocation) {
            setLatitude(String(venueDraftLocation.lat));
            setLongitude(String(venueDraftLocation.lng));
            setAddress(venueDraftLocation.address ?? '');
        }
    }

    const handleSelectDraftLocation = (nextDraft: VenueDraftLocation) => {
        setPrevDraftLocation(nextDraft);
        setAddress(nextDraft.address ?? '');
        setLatitude(String(nextDraft.lat));
        setLongitude(String(nextDraft.lng));
        setVenueDraftLocation(nextDraft);
    };

    return (
        <VenueFormPaneContent
            {...props}
            address={address}
            latitude={latitude}
            longitude={longitude}
            onAddressChange={setAddress}
            onLatitudeChange={setLatitude}
            onLongitudeChange={setLongitude}
            onSelectDraftLocation={handleSelectDraftLocation}
        />
    );
}

function VenueFormPaneContent({
    initialName,
    onBack,
    onCreated,
    address,
    latitude,
    longitude,
    onAddressChange,
    onLatitudeChange,
    onLongitudeChange,
    onSelectDraftLocation,
}: VenueFormPaneContentProps) {
    const { t, i18n } = useTranslation();
    const queryClient = useQueryClient();

    const [placeQuery, setPlaceQuery] = useState(initialName);
    const [debouncedPlaceQuery, debouncedPlaceQueryControl] = useDebounce(placeQuery.trim(), 350);
    const [isPlaceDropdownOpen, setIsPlaceDropdownOpen] = useState(Boolean(initialName.trim()));
    const [isPlaceComposing, setIsPlaceComposing] = useState(false);
    const [placeHighlight, setPlaceHighlight] = useState<{ query: string; index: number }>({
        query: '',
        index: -1,
    });

    const [officialName, setOfficialName] = useState(initialName);
    const [debouncedOfficialName] = useDebounce(officialName.trim(), 300);
    const [conflictVenue, setConflictVenue] = useState<VenueSummary | null>(null);
    const [englishName, setEnglishName] = useState('');
    const [capacity, setCapacity] = useState('');
    const [links, setLinks] = useState<string[]>(['']);

    const placeContainerRef = useRef<HTMLDivElement>(null);

    const { mutateAsync: createVenue, isPending } = usePostVenues();

    const { data: existingVenueCandidates } = useGetVenuesSearch(
        { query: debouncedOfficialName, limit: 5 },
        {
            query: {
                enabled: debouncedOfficialName.length >= 1,
                staleTime: 5 * 60 * 1000,
            },
        }
    );

    const normalizedOfficialName = normalizeVenueName(officialName);
    const matchedExistingVenue: VenueSummary | null =
        normalizedOfficialName.length > 0 && Array.isArray(existingVenueCandidates)
            ? existingVenueCandidates.find(
                (v) => normalizeVenueName(v?.officialName ?? '') === normalizedOfficialName
            ) ?? null
            : null;
    const duplicateVenue = conflictVenue ?? matchedExistingVenue;

    // The same venue may already be registered under a name in another language:
    // surface registered venues near the picked coordinates so they can be reused.
    const parsedDraftLat = Number.parseFloat(latitude);
    const parsedDraftLng = Number.parseFloat(longitude);
    const hasValidDraftCoords =
        Number.isFinite(parsedDraftLat) &&
        Number.isFinite(parsedDraftLng) &&
        Math.abs(parsedDraftLat) <= 90 &&
        Math.abs(parsedDraftLng) <= 180;
    const [debouncedDraftCoords] = useDebounce(
        hasValidDraftCoords ? { latitude: parsedDraftLat, longitude: parsedDraftLng } : null,
        300,
        { equalityFn: (a, b) => a?.latitude === b?.latitude && a?.longitude === b?.longitude }
    );
    const { data: nearbyVenueData } = useGetVenuesNearby(
        debouncedDraftCoords ?? { latitude: 0, longitude: 0 },
        {
            query: {
                enabled: debouncedDraftCoords !== null,
                staleTime: 5 * 60 * 1000,
            },
        }
    );
    const nearbyVenues =
        debouncedDraftCoords !== null && Array.isArray(nearbyVenueData)
            ? nearbyVenueData.filter((v) => v.id && v.id !== duplicateVenue?.id)
            : [];

    const pinFallbackHint = t(
        'venueForm.fields.pinFallbackHint',
        "Can't find the place? Click its location on the map to drop a pin and fill in the coordinates and address."
    );
    const showPinFallbackHint = !isPlaceDropdownOpen && placeQuery.trim().length > 0 && !hasValidDraftCoords;

    useClickOutside(placeContainerRef, () => setIsPlaceDropdownOpen(false));

    const lang = i18n.language || 'ko';
    const shouldSearchPlaces =
        isPlaceDropdownOpen && !isPlaceComposing && debouncedPlaceQuery.length >= 1;

    const {
        data: rawPlaceResults,
        isFetching: isSearchingPlaces,
        isError: isPlaceSearchError,
        refetch: refetchPlaceSearch,
    } = useQuery({
        queryKey: ['venue-place-search', debouncedPlaceQuery, lang],
        queryFn: ({ signal }) => searchPlaces(debouncedPlaceQuery, lang, signal),
        enabled: shouldSearchPlaces,
        retry: false,
        staleTime: 5 * 60 * 1000,
        gcTime: 10 * 60 * 1000,
    });

    const placeResults: PlaceSearchResult[] =
        shouldSearchPlaces && !isPlaceSearchError && Array.isArray(rawPlaceResults)
            ? rawPlaceResults
            : [];

    const placeHighlightedIndex =
        placeHighlight.query === debouncedPlaceQuery &&
            placeHighlight.index >= 0 &&
            placeHighlight.index < placeResults.length
            ? placeHighlight.index
            : -1;

    const handleSelectPlace = (place: PlaceSearchResult) => {
        const nextDraft: VenueDraftLocation = {
            lat: place.lat,
            lng: place.lng,
            address: place.address,
        };
        if (place.name) {
            setOfficialName(place.name);
        }
        setConflictVenue(null);
        setPlaceQuery(place.name);
        setIsPlaceDropdownOpen(false);
        setPlaceHighlight({ query: '', index: -1 });
        onSelectDraftLocation(nextDraft);
    };

    const handlePlaceKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
        if (e.key === 'Enter') {
            if (isPlaceComposing || e.nativeEvent.isComposing || e.keyCode === 229) return;
            e.preventDefault();
            if (isPlaceDropdownOpen && placeHighlightedIndex >= 0 && placeHighlightedIndex < placeResults.length) {
                handleSelectPlace(placeResults[placeHighlightedIndex]);
            } else if (placeQuery.trim().length >= 1) {
                const trimmed = placeQuery.trim();
                const wasOpen = isPlaceDropdownOpen;
                setIsPlaceDropdownOpen(true);
                if (trimmed !== debouncedPlaceQuery) {
                    debouncedPlaceQueryControl.flush();
                } else if (wasOpen && !isSearchingPlaces && isPlaceSearchError) {
                    void refetchPlaceSearch();
                }
            }
            return;
        }

        if (!isPlaceDropdownOpen || placeResults.length === 0) {
            if (e.key === 'Escape') {
                setIsPlaceDropdownOpen(false);
            }
            return;
        }

        if (e.key === 'ArrowDown') {
            e.preventDefault();
            setPlaceHighlight({
                query: debouncedPlaceQuery,
                index: placeHighlightedIndex < placeResults.length - 1 ? placeHighlightedIndex + 1 : 0,
            });
        } else if (e.key === 'ArrowUp') {
            e.preventDefault();
            setPlaceHighlight({
                query: debouncedPlaceQuery,
                index: placeHighlightedIndex > 0 ? placeHighlightedIndex - 1 : placeResults.length - 1,
            });
        } else if (e.key === 'Escape') {
            setIsPlaceDropdownOpen(false);
        }
    };

    const handleSubmit = async (e: React.FormEvent) => {
        e.preventDefault();

        const trimmedName = officialName.trim();
        const parsedLat = Number.parseFloat(latitude);
        const parsedLng = Number.parseFloat(longitude);

        if (
            !trimmedName ||
            Number.isNaN(parsedLat) ||
            Number.isNaN(parsedLng) ||
            parsedLat < -90 ||
            parsedLat > 90 ||
            parsedLng < -180 ||
            parsedLng > 180
        ) {
            toast.error(
                t(
                    'venueForm.missingFields',
                    'Official venue name and valid latitude/longitude are required. (Click on the map or search a place)'
                )
            );
            return;
        }

        const parsedCapacity = capacity.trim() ? Number.parseInt(capacity.trim(), 10) : undefined;
        if (parsedCapacity !== undefined && (Number.isNaN(parsedCapacity) || parsedCapacity <= 0)) {
            toast.error(t('venueForm.invalidCapacity', 'Capacity must be a positive number.'));
            return;
        }

        const cleanedLinks = links.map((l) => l.trim()).filter(Boolean);

        const payload: VenueInput = {
            officialName: trimmedName,
            englishName: englishName.trim() || undefined,
            latitude: parsedLat,
            longitude: parsedLng,
            address: address.trim() || undefined,
            capacity: parsedCapacity,
            relatedLinks: cleanedLinks.length > 0 ? cleanedLinks : undefined,
        };

        try {
            const created = await createVenue({ data: payload });
            queryClient.invalidateQueries({ queryKey: VENUE_SEARCH_QUERY_KEY_PREFIX });
            queryClient.invalidateQueries({ queryKey: ['/venues'] });
            toast.success(t('venueForm.createSuccess', 'New venue registered and selected.'));
            onCreated(created);
        } catch (error: any) {
            const conflictData = error?.response?.data;
            if (error?.response?.status === 409 && conflictData?.code === 'VENUE_ALREADY_EXISTS') {
                const existing = conflictData?.existingVenue as VenueSummary | undefined;
                if (existing?.id) {
                    setConflictVenue(existing);
                    queryClient.invalidateQueries({ queryKey: VENUE_SEARCH_QUERY_KEY_PREFIX });
                }
                toast.apiError(
                    error,
                    t('venueForm.duplicateExists', 'This venue is already registered. Please select the existing venue.')
                );
                return;
            }
            toast.apiError(error, t('venueForm.createFail', 'Failed to register venue.'));
        }
    };

    return (
        <div className="w-full h-full flex flex-col animate-in fade-in slide-in-from-left-4 duration-300 overflow-hidden">
            {/* Header (좌측 상단 뒤로가기 버튼) */}
            <div className="flex items-center gap-2 p-4 border-b border-border/50 shrink-0">
                <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    onClick={onBack}
                    className="rounded-full w-8 h-8 hover:bg-muted shrink-0"
                    disabled={isPending}
                    title={t('buttons.back', 'Back')}
                    aria-label={t('buttons.back', 'Back')}
                >
                    <ArrowLeft className="w-4 h-4 text-foreground" />
                </Button>
                <h2 className="font-bold text-lg text-primary flex items-center gap-1.5 min-w-0">
                    <MapPin className="w-4 h-4 shrink-0" />
                    <span className="truncate">{t('venueForm.title', 'Register New Venue')}</span>
                </h2>
            </div>

            <ScrollArea className="flex-1 min-h-0">
                <form onSubmit={handleSubmit} className="flex flex-col gap-4 p-3 px-4 w-full min-w-0">
                    <div className="flex flex-col gap-3">
                        {/* 장소 검색으로 공식 이름/주소/좌표 자동 완성 */}
                        <div className="space-y-1 relative" ref={placeContainerRef}>
                            <Label htmlFor="venue-place-search" className="text-xs font-bold text-muted-foreground">
                                {t('venueForm.fields.placeSearch', 'Google Maps Place Search (Auto-fill)')}
                            </Label>
                            <div className="relative flex items-center gap-1.5 min-w-0">
                                <div className="relative flex-1 min-w-0">
                                    <Search className="absolute left-2.5 top-1/2 -translate-y-1/2 w-3.5 h-3.5 text-muted-foreground pointer-events-none" />
                                    <Input
                                        id="venue-place-search"
                                        value={placeQuery}
                                        onChange={(e) => {
                                            setPlaceQuery(e.target.value);
                                            setIsPlaceDropdownOpen(true);
                                            setPlaceHighlight({ query: '', index: -1 });
                                        }}
                                        onFocus={() => {
                                            if (placeQuery.trim().length >= 1) {
                                                setIsPlaceDropdownOpen(true);
                                            }
                                        }}
                                        onCompositionStart={() => setIsPlaceComposing(true)}
                                        onCompositionEnd={(e) => {
                                            setIsPlaceComposing(false);
                                            setPlaceQuery(e.currentTarget.value);
                                            setIsPlaceDropdownOpen(true);
                                            setPlaceHighlight({ query: '', index: -1 });
                                        }}
                                        onBlur={() => setIsPlaceComposing(false)}
                                        onKeyDown={handlePlaceKeyDown}
                                        placeholder={t(
                                            'venueForm.fields.placeSearchPlaceholder',
                                            'Search a place to auto-fill address and coordinates...'
                                        )}
                                        autoComplete="off"
                                        className="h-8 text-xs pl-8 pr-8 bg-background border-input"
                                        disabled={isPending}
                                    />
                                    {isSearchingPlaces && (
                                        <Loader2 className="absolute right-2.5 top-1/2 -translate-y-1/2 w-3.5 h-3.5 animate-spin text-muted-foreground" />
                                    )}
                                </div>
                            </div>

                            {isPlaceDropdownOpen && !isPlaceComposing && debouncedPlaceQuery.length >= 1 && (
                                <div className="absolute left-0 right-0 top-full mt-1 z-50 rounded-md border border-border bg-popover text-popover-foreground shadow-md max-h-52 overflow-y-auto">
                                    {placeResults.length > 0 ? (
                                        <>
                                        {placeResults.map((place, idx) => (
                                            <button
                                                key={`${place.id}-${idx}`}
                                                type="button"
                                                onClick={() => handleSelectPlace(place)}
                                                onMouseEnter={() =>
                                                    setPlaceHighlight({ query: debouncedPlaceQuery, index: idx })
                                                }
                                                className={cn(
                                                    'w-full text-left px-2.5 py-1.5 text-xs flex items-start justify-between gap-2 border-b border-border/50 last:border-0 transition-colors',
                                                    placeHighlightedIndex === idx
                                                        ? 'bg-accent text-accent-foreground'
                                                        : 'hover:bg-muted/60'
                                                )}
                                            >
                                                <div className="min-w-0 flex-1">
                                                    <div className="font-medium truncate">{place.name}</div>
                                                    {place.address && (
                                                        <div className="text-[10px] text-muted-foreground truncate">
                                                            {place.address}
                                                        </div>
                                                    )}
                                                </div>
                                            </button>
                                        ))}
                                        <div className="px-3 py-1.5 text-[10px] text-muted-foreground border-t border-border/50 space-y-0.5">
                                            <div className="flex items-start gap-1">
                                                <MapPin className="w-3 h-3 shrink-0 mt-px text-primary" />
                                                <span>{pinFallbackHint}</span>
                                            </div>
                                            <div className="text-right">
                                                {t('venueForm.fields.placeSearchAttribution', '© OpenStreetMap contributors')}
                                            </div>
                                        </div>
                                        </>
                                    ) : !isSearchingPlaces && isPlaceSearchError ? (
                                        <div className="px-3 py-2 text-xs text-destructive text-center">
                                            {t(
                                                'venueForm.fields.placeSearchError',
                                                'An error occurred while searching for places. Please enter coordinates manually or click on the map.'
                                            )}
                                        </div>
                                    ) : !isSearchingPlaces ? (
                                        <div className="px-3 py-2 text-xs text-muted-foreground text-center">
                                            {t(
                                                'venueForm.fields.placeNoResults',
                                                'No matching places found. Click the location on the map to drop a pin, and enter the official name manually.'
                                            )}
                                        </div>
                                    ) : null}
                                </div>
                            )}
                            {showPinFallbackHint && (
                                <div className="flex items-start gap-1 text-[10px] text-muted-foreground pt-0.5">
                                    <MapPin className="w-3 h-3 shrink-0 mt-px text-primary" />
                                    <div>
                                        <p>{pinFallbackHint}</p>
                                        <p className="md:hidden">
                                            {t('venueForm.fields.pinFallbackMobileHint', {
                                                mapTab: t('nav.map', 'Map'),
                                                defaultValue: "On mobile, open the '{{mapTab}}' tab at the bottom, tap the location, then come back here.",
                                            })}
                                        </p>
                                    </div>
                                </div>
                            )}
                        </div>

                        <div className="space-y-1">
                            <Label htmlFor="venue-official-name" className="text-xs font-bold text-muted-foreground">
                                {t('venueForm.fields.officialName', 'Official Name')} <span className="text-destructive">*</span>
                            </Label>
                            <Input
                                id="venue-official-name"
                                value={officialName}
                                onChange={(e) => {
                                    setOfficialName(e.target.value);
                                    setConflictVenue(null);
                                }}
                                placeholder={t('venueForm.fields.officialNamePlaceholder', 'Official venue name')}
                                className="h-8 text-xs bg-background border-input"
                                disabled={isPending}
                            />
                            {duplicateVenue && (
                                <div className="mt-1.5 rounded-md border border-amber-500/40 bg-amber-500/10 p-2 text-xs space-y-1.5">
                                    <div className="font-medium text-foreground">
                                        {t('venueForm.duplicateExists', 'This venue is already registered. Please select the existing venue.')}
                                    </div>
                                    <div className="flex items-center justify-between gap-2">
                                        <div className="min-w-0 flex-1">
                                            <div className="font-semibold truncate">{duplicateVenue.officialName}</div>
                                            {duplicateVenue.address && (
                                                <div className="text-[10px] text-muted-foreground truncate">
                                                    {duplicateVenue.address}
                                                </div>
                                            )}
                                        </div>
                                        <Button
                                            type="button"
                                            size="sm"
                                            variant="secondary"
                                            className="h-7 px-2 text-xs shrink-0"
                                            onClick={() => onCreated(duplicateVenue)}
                                        >
                                            {t('venueForm.useExisting', 'Use existing venue')}
                                        </Button>
                                    </div>
                                </div>
                            )}
                        </div>

                        <div className="space-y-1">
                            <Label htmlFor="venue-english-name" className="text-xs font-bold text-muted-foreground">
                                {t('venueForm.fields.englishName', 'English Name (Optional)')}
                            </Label>
                            <Input
                                id="venue-english-name"
                                value={englishName}
                                onChange={(e) => setEnglishName(e.target.value)}
                                placeholder={t('venueForm.fields.englishNamePlaceholder', 'e.g., Tokyo Dome (used for search)')}
                                className="h-8 text-xs bg-background border-input"
                                disabled={isPending}
                            />
                        </div>

                        <div className="space-y-1">
                            <Label htmlFor="venue-address" className="text-xs font-bold text-muted-foreground">
                                {t('venueForm.fields.address', 'Address')}
                            </Label>
                            <Input
                                id="venue-address"
                                value={address}
                                onChange={(e) => onAddressChange(e.target.value)}
                                placeholder={t('venueForm.fields.addressPlaceholder', 'e.g., 2-3 Kitanomarukoen, Chiyoda City, Tokyo')}
                                className="h-8 text-xs bg-background border-input"
                                disabled={isPending}
                            />
                        </div>

                        <div className="space-y-1.5">
                            <div className="flex flex-wrap items-center justify-between gap-x-2 gap-y-0.5">
                                <Label className="text-xs font-bold text-muted-foreground">
                                    {t('venueForm.fields.coordinates', 'Coordinates (Lat / Lng)')} <span className="text-destructive">*</span>
                                </Label>
                                <span className="text-[10px] text-primary font-medium">
                                    {t('venueForm.fields.mapClickHint', 'Click on the map to pick')}
                                </span>
                            </div>
                            <div className="grid grid-cols-2 gap-2">
                                <div className="space-y-1 min-w-0">
                                    <Input
                                        id="venue-latitude"
                                        type="number"
                                        step="any"
                                        value={latitude}
                                        onChange={(e) => onLatitudeChange(e.target.value)}
                                        placeholder={t('venueForm.fields.latitudePlaceholder', 'Latitude (e.g., 35.6933)')}
                                        className="h-8 text-xs bg-background border-input"
                                        disabled={isPending}
                                    />
                                </div>
                                <div className="space-y-1 min-w-0">
                                    <Input
                                        id="venue-longitude"
                                        type="number"
                                        step="any"
                                        value={longitude}
                                        onChange={(e) => onLongitudeChange(e.target.value)}
                                        placeholder={t('venueForm.fields.longitudePlaceholder', 'Longitude (e.g., 139.7498)')}
                                        className="h-8 text-xs bg-background border-input"
                                        disabled={isPending}
                                    />
                                </div>
                            </div>
                            {nearbyVenues.length > 0 && (
                                <div className="mt-1.5 rounded-md border border-amber-500/40 bg-amber-500/10 p-2 text-xs space-y-1.5">
                                    <div className="font-medium text-foreground">
                                        {t(
                                            'venueForm.nearbyExisting',
                                            'Venues already registered near this location. If it is the same venue (possibly under a name in another language), select it instead of registering a new one.'
                                        )}
                                    </div>
                                    <ul className="space-y-1">
                                        {nearbyVenues.map((venue) => (
                                            <li key={venue.id}>
                                                <button
                                                    type="button"
                                                    onClick={() => onCreated(venue)}
                                                    className="w-full min-w-0 flex items-center justify-between gap-2 rounded px-1.5 py-1 text-left hover:bg-amber-500/15 focus:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                                                >
                                                    <span className="min-w-0 flex-1">
                                                        <span className="block font-semibold truncate">{venue.officialName}</span>
                                                        {venue.address && (
                                                            <span className="block text-[10px] text-muted-foreground truncate">
                                                                {venue.address}
                                                            </span>
                                                        )}
                                                    </span>
                                                    <span className="shrink-0 text-[10px] text-muted-foreground">
                                                        {t('venueForm.distanceMeters', {
                                                            count: Math.round(venue.distanceMeters),
                                                            defaultValue: '{{count}} m',
                                                        })}
                                                    </span>
                                                </button>
                                            </li>
                                        ))}
                                    </ul>
                                </div>
                            )}
                        </div>

                        <div className="space-y-1">
                            <Label htmlFor="venue-capacity" className="text-xs font-bold text-muted-foreground">
                                {t('venueForm.fields.capacity', 'Capacity (Optional)')}
                            </Label>
                            <Input
                                id="venue-capacity"
                                type="number"
                                min="1"
                                value={capacity}
                                onChange={(e) => setCapacity(e.target.value)}
                                placeholder={t('venueForm.fields.capacityPlaceholder', 'e.g., 2000')}
                                className="h-8 text-xs bg-background border-input"
                                disabled={isPending}
                            />
                        </div>

                        <RelatedLinksInput
                            label={t('venueForm.fields.relatedLinks', 'Related Links (Optional)')}
                            links={links}
                            onChange={setLinks}
                            disabled={isPending}
                        />
                    </div>

                    <Button
                        type="submit"
                        disabled={isPending}
                        className="w-full font-bold shadow-sm h-9 bg-primary text-primary-foreground hover:bg-primary/90 mt-2"
                    >
                        {isPending ? <Loader2 className="w-4 h-4 mr-2 animate-spin" /> : <Save className="w-4 h-4 mr-2" />}
                        {t('buttons.register', 'Register')}
                    </Button>
                </form>
            </ScrollArea>
        </div>
    );
}
