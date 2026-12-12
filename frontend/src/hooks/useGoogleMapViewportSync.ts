import { useCallback, useEffect, useRef, type MutableRefObject } from 'react';
import type { EventSummary } from '../api/generated/model';
import { useEventStore, type VenueDraftLocation } from '../store/useEventStore';

export function getEventCoords(
    event: Pick<EventSummary, 'latitude' | 'longitude'> | null | undefined
): { lat: number; lng: number } | null {
    const lat = event?.latitude;
    const lng = event?.longitude;
    if (
        typeof lat !== 'number' ||
        typeof lng !== 'number' ||
        !Number.isFinite(lat) ||
        !Number.isFinite(lng) ||
        (lat === 0 && lng === 0)
    ) {
        return null;
    }
    return { lat, lng };
}

interface UseGoogleMapViewportSyncParams {
    mapRef: MutableRefObject<google.maps.Map | null>;
    lastAutoFitKeyRef: MutableRefObject<string | null>;
    hasMovedToTargetRef: MutableRefObject<boolean>;
    activeFilterKey?: string;
    isFilterDataReady: boolean;
    isMapLoaded: boolean;
    events: EventSummary[];
    selectedEvent: EventSummary | null;
    venueDraftLocation: VenueDraftLocation | null;
}

export function useGoogleMapViewportSync({
    mapRef,
    lastAutoFitKeyRef,
    hasMovedToTargetRef,
    activeFilterKey,
    isFilterDataReady,
    isMapLoaded,
    events,
    selectedEvent,
    venueDraftLocation,
}: UseGoogleMapViewportSyncParams): {
    scheduleIdleBoundsUpdate: (callback: () => void, delayMs?: number) => void;
} {
    const mapCenterTarget = useEventStore((state) => state.mapCenterTarget);
    const setMapCenterTarget = useEventStore((state) => state.setMapCenterTarget);
    const idleTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

    const scheduleIdleBoundsUpdate = useCallback((callback: () => void, delayMs = 300) => {
        if (idleTimerRef.current) {
            clearTimeout(idleTimerRef.current);
        }
        idleTimerRef.current = setTimeout(callback, delayMs);
    }, []);
    useEffect(() => {
        if (!activeFilterKey) {
            lastAutoFitKeyRef.current = null;
            return;
        }
        if (!isMapLoaded || !isFilterDataReady || !mapRef.current) return;
        if (lastAutoFitKeyRef.current === activeFilterKey) return;

        lastAutoFitKeyRef.current = activeFilterKey;

        const coords = events
            .map((ev) => getEventCoords(ev))
            .filter((coord): coord is { lat: number; lng: number } => coord !== null);

        if (coords.length === 0) return;

        const uniqueKeys = new Set(coords.map((c) => `${c.lat},${c.lng}`));
        if (uniqueKeys.size === 1) {
            mapRef.current.panTo(coords[0]);
            const currentZoom = mapRef.current.getZoom();
            if (currentZoom !== undefined && currentZoom < 13) {
                mapRef.current.setZoom(14);
            }
            return;
        }

        const bounds = new google.maps.LatLngBounds();
        coords.forEach((c) => bounds.extend(c));
        mapRef.current.fitBounds(bounds, 80);
    }, [activeFilterKey, isFilterDataReady, isMapLoaded, events, mapRef, lastAutoFitKeyRef]);

    useEffect(() => {
        return () => {
            if (idleTimerRef.current) {
                clearTimeout(idleTimerRef.current);
            }
        };
    }, []);

    useEffect(() => {
        if (selectedEvent && mapRef.current) {
            const coords = getEventCoords(selectedEvent);
            if (coords) {
                mapRef.current.panTo(coords);
            }
        }
    }, [selectedEvent, mapRef]);

    useEffect(() => {
        if (venueDraftLocation && mapRef.current) {
            mapRef.current.panTo({ lat: venueDraftLocation.lat, lng: venueDraftLocation.lng });
        }
    }, [venueDraftLocation, mapRef]);

    useEffect(() => {
        const map = mapRef.current;
        if (!mapCenterTarget || !isMapLoaded || !map) return;
        const { lat, lng, zoom } = mapCenterTarget;
        if (zoom === undefined) {
            map.panTo({ lat, lng });
        } else {
            map.moveCamera({ center: { lat, lng }, zoom: Math.max(map.getZoom() ?? 0, zoom) });
        }
        hasMovedToTargetRef.current = true;
        // 비워 두지 않으면 다른 페이지에 다녀와 지도를 새로 열 때 예전 목적지로 다시 움직인다
        setMapCenterTarget(null);
    }, [mapCenterTarget, isMapLoaded, mapRef, hasMovedToTargetRef, setMapCenterTarget]);

    return { scheduleIdleBoundsUpdate };
}
