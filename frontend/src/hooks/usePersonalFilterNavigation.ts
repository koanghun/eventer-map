import { useLocation, useNavigate, useSearchParams } from 'react-router-dom';
import { format } from 'date-fns';
import { useEventStore } from '../store/useEventStore';
import { GetEventsMyAction } from '../api/generated/model';

export type PersonalFilter = 'bookmarked' | 'attending' | 'following';

const deleteParams = (params: URLSearchParams, keys: string[]) => {
    keys.forEach((key) => params.delete(key));
};

/**
 * 북마크/참가/팔로우 출연자 개인 필터의 활성 상태와 토글 동작.
 * 활성 필터를 다시 누르면 해제되고, 다른 필터를 누르면 전환된다 (한 번에 하나만 활성).
 */
export function usePersonalFilterNavigation() {
    const location = useLocation();
    const navigate = useNavigate();
    const [searchParams] = useSearchParams();
    const clearSelection = useEventStore((state) => state.clearSelection);

    const isMapPage = location.pathname === '/';
    const myAction = isMapPage ? searchParams.get('myAction') : null;
    // MapPage와 동일하게 followingArtists가 myAction보다 우선한다.
    const activeFilter: PersonalFilter | null = !isMapPage
        ? null
        : searchParams.get('followingArtists') === 'true'
            ? 'following'
            : myAction === GetEventsMyAction.bookmarked
                ? 'bookmarked'
                : myAction === GetEventsMyAction.attending
                    ? 'attending'
                    : null;

    const navigateWithUpdatedParams = (updater: (nextParams: URLSearchParams) => void) => {
        clearSelection();
        const nextParams = new URLSearchParams(isMapPage ? location.search : '');
        updater(nextParams);
        const query = nextParams.toString();
        navigate(query ? `/?${query}` : '/', { replace: isMapPage });
    };

    const toggleFilter = (filter: PersonalFilter) => {
        const isTogglingOff = activeFilter === filter;

        navigateWithUpdatedParams((nextParams) => {
            if (isTogglingOff) {
                deleteParams(nextParams, ['myAction', 'followingArtists', 'newEventsSince', 'start', 'end']);
                return;
            }
            if (filter === 'following') {
                deleteParams(nextParams, ['newEventsSince', 'myAction', 'artistId', 'artistName', 'venueId', 'venueName', 'end']);
                nextParams.set('followingArtists', 'true');
                if (!nextParams.get('start')) {
                    nextParams.set('start', format(new Date(), 'yyyy-MM-dd'));
                }
                return;
            }
            deleteParams(nextParams, [
                'followingArtists',
                'newEventsSince',
                'artistId',
                'artistName',
                'venueId',
                'venueName',
                'start',
                'end',
            ]);
            nextParams.set('myAction', filter === 'bookmarked' ? GetEventsMyAction.bookmarked : GetEventsMyAction.attending);
        });
    };

    return { activeFilter, toggleFilter };
}
