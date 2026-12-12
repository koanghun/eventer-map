import type { EventSummary } from '../api/generated/model';
import { useGetArtistsArtistId } from '../api/generated/artists/artists';
import { useGetEventsEventId } from '../api/generated/events/events';

/**
 * 선택했지만 지금 검색 결과(기간·카테고리 등)에 없는 이벤트. 검색 조건을 바꾸지 않고 지도에 마커를 그릴 수 있게 한다.
 * 마스코트나 공유 링크로 선택하면 일부 정보만 있으므로 나머지는 상세 조회로 채운다.
 */
export function useUnlistedSelectedEvent(
    events: EventSummary[],
    selectedEvent: EventSummary | null
): EventSummary | null {
    const id = selectedEvent?.id ?? '';
    const isUnlisted = id !== '' && !events.some((event) => event.id === id);
    const { data: detail } = useGetEventsEventId(id, { query: { enabled: isUnlisted } });

    const topArtist = detail?.artists?.[0];
    const topArtistId = topArtist?.id ?? '';
    const { data: artist } = useGetArtistsArtistId(topArtistId, {
        query: {
            enabled: isUnlisted && topArtistId !== '' && !selectedEvent?.topArtistName,
            staleTime: 5 * 60 * 1000,
        },
    });

    if (!selectedEvent || !isUnlisted) return null;
    return {
        ...selectedEvent,
        ...detail,
        latitude: selectedEvent.latitude ?? detail?.venue?.latitude,
        longitude: selectedEvent.longitude ?? detail?.venue?.longitude,
        venueId: selectedEvent.venueId ?? detail?.venue?.id,
        venueName: selectedEvent.venueName ?? detail?.venue?.officialName,
        topArtistName: selectedEvent.topArtistName ?? topArtist?.officialName,
        topArtistProfileImageUrl: selectedEvent.topArtistProfileImageUrl ?? artist?.profileImageUrl,
    };
}
