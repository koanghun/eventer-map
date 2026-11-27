import { useEffect } from 'react';
import type { SetURLSearchParams } from 'react-router-dom';
import type { GetEventsMyAction } from '../api/generated/model';

interface UseSanitizePersonalFilterParamsArgs {
    rawMyAction: string | null;
    myAction: GetEventsMyAction | undefined;
    rawFollowingArtists: string | null;
    isFollowingArtistsParam: boolean;
    rawNewEventsSince: string | null;
    validNewEventsSince: string | undefined;
    isAuthLoading: boolean;
    isAuthenticated: boolean;
    searchParams: URLSearchParams;
    setSearchParams: SetURLSearchParams;
}

export function useSanitizePersonalFilterParams({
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
}: UseSanitizePersonalFilterParamsArgs): void {
    useEffect(() => {
        if (!rawMyAction && !rawFollowingArtists && !rawNewEventsSince) return;
        const newParams = new URLSearchParams(searchParams);
        let changed = false;

        if (rawMyAction && (!myAction || (!isAuthLoading && !isAuthenticated) || isFollowingArtistsParam)) {
            newParams.delete('myAction');
            changed = true;
        }
        if (rawFollowingArtists && (!isFollowingArtistsParam || (!isAuthLoading && !isAuthenticated))) {
            newParams.delete('followingArtists');
            changed = true;
        }
        if (
            rawNewEventsSince &&
            (!isFollowingArtistsParam || !validNewEventsSince || (!isAuthLoading && !isAuthenticated))
        ) {
            newParams.delete('newEventsSince');
            changed = true;
        }
        if (changed) {
            setSearchParams(newParams, { replace: true });
        }
    }, [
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
    ]);
}
