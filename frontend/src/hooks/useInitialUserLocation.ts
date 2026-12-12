import { useEffect, type MutableRefObject } from 'react';

/** Centers the map on the browser's location once; without permission the default map center stays. */
export function useInitialUserLocation(
    lastAutoFitKeyRef: MutableRefObject<string | null>,
    hasMovedToTargetRef: MutableRefObject<boolean>,
    onResolved: (coords: { lat: number; lng: number }) => void
): void {
    useEffect(() => {
        if (!('geolocation' in navigator)) return;
        let cancelled = false;

        navigator.geolocation.getCurrentPosition(
            (position) => {
                if (cancelled || lastAutoFitKeyRef.current !== null || hasMovedToTargetRef.current) return;
                onResolved({
                    lat: position.coords.latitude,
                    lng: position.coords.longitude,
                });
            }
        );

        return () => {
            cancelled = true;
        };
    }, [lastAutoFitKeyRef, hasMovedToTargetRef, onResolved]);
}
