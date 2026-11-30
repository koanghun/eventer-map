import { useEffect, useState } from 'react';
import type { SetURLSearchParams } from 'react-router-dom';
import { useGetEventsEventId } from '../api/generated/events/events';
import { useEventStore } from '../store/useEventStore';

export const SHARED_EVENT_PARAM = 'eventId';

/**
 * 공유 링크(`/?eventId=...`)로 진입하면 해당 이벤트 상세를 열고 지도를 공연장으로 이동한 뒤 파라미터를 제거한다.
 */
export function useSharedEventDeepLink(
    searchParams: URLSearchParams,
    setSearchParams: SetURLSearchParams
): void {
    const sharedEventId = searchParams.get(SHARED_EVENT_PARAM);
    const [pendingCenterId, setPendingCenterId] = useState<string | null>(null);
    const selectEvent = useEventStore((state) => state.selectEvent);
    const setMapCenterTarget = useEventStore((state) => state.setMapCenterTarget);

    useEffect(() => {
        if (!sharedEventId) return;
        selectEvent({ id: sharedEventId });
        setPendingCenterId(sharedEventId);
        const nextParams = new URLSearchParams(searchParams);
        nextParams.delete(SHARED_EVENT_PARAM);
        setSearchParams(nextParams, { replace: true });
    }, [sharedEventId, searchParams, setSearchParams, selectEvent]);

    const { data: sharedEvent, isError } = useGetEventsEventId(pendingCenterId ?? '', {
        query: { enabled: Boolean(pendingCenterId) },
    });

    useEffect(() => {
        if (!pendingCenterId) return;
        if (isError) {
            setPendingCenterId(null);
            return;
        }
        if (sharedEvent?.id !== pendingCenterId) return;
        const lat = sharedEvent.venue?.latitude;
        const lng = sharedEvent.venue?.longitude;
        if (typeof lat === 'number' && typeof lng === 'number') {
            setMapCenterTarget({ lat, lng });
        }
        setPendingCenterId(null);
    }, [pendingCenterId, sharedEvent, isError, setMapCenterTarget]);
}
