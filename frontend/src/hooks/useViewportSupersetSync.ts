import { useEffect } from 'react';

interface MapBounds {
    minLat: number;
    maxLat: number;
    minLng: number;
    maxLng: number;
}

interface UseViewportSupersetSyncParams {
    viewportFilterKey: string;
    syncViewportFilterKey: (filterKey: string) => void;
    shouldBypassBounds: boolean;
    isEventsLoading: boolean;
    isEventsPlaceholderData: boolean;
    hasMore: boolean | undefined;
    hasEventsData: boolean;
    mapBounds: MapBounds | null;
    queryLimit: number;
    recordViewportQueryOutcome: (
        filterKey: string,
        bounds: MapBounds,
        limit: number,
        hasMore: boolean
    ) => void;
}

export function useViewportSupersetSync({
    viewportFilterKey,
    syncViewportFilterKey,
    shouldBypassBounds,
    isEventsLoading,
    isEventsPlaceholderData,
    hasMore,
    hasEventsData,
    mapBounds,
    queryLimit,
    recordViewportQueryOutcome,
}: UseViewportSupersetSyncParams): void {
    useEffect(() => {
        syncViewportFilterKey(viewportFilterKey);
    }, [viewportFilterKey, syncViewportFilterKey]);

    useEffect(() => {
        if (!shouldBypassBounds && !isEventsLoading && !isEventsPlaceholderData && hasEventsData && mapBounds) {
            recordViewportQueryOutcome(
                viewportFilterKey,
                mapBounds,
                queryLimit,
                Boolean(hasMore)
            );
        }
    }, [
        shouldBypassBounds,
        isEventsLoading,
        isEventsPlaceholderData,
        hasEventsData,
        hasMore,
        mapBounds,
        queryLimit,
        viewportFilterKey,
        recordViewportQueryOutcome,
    ]);
}
