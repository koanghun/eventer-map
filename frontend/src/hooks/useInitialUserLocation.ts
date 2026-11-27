import { useEffect, type MutableRefObject } from 'react';

async function fetchIpGeolocation(signal: AbortSignal): Promise<{ lat: number; lng: number } | null> {
    try {
        const response = await fetch('https://ipapi.co/json/', { signal });
        if (!response.ok) return null;
        const data = await response.json();
        if (typeof data?.latitude === 'number' && typeof data?.longitude === 'number') {
            return { lat: data.latitude, lng: data.longitude };
        }
        return null;
    } catch (ipError) {
        if (!signal.aborted) {
            console.error('IP Location failed too:', ipError);
        }
        return null;
    }
}

export function useInitialUserLocation(
    lastAutoFitKeyRef: MutableRefObject<string | null>,
    onResolved: (coords: { lat: number; lng: number }) => void
): void {
    useEffect(() => {
        let cancelled = false;
        const abortController = new AbortController();

        const fetchLocation = () => {
            if ('geolocation' in navigator) {
                navigator.geolocation.getCurrentPosition(
                    (position) => {
                        if (cancelled || lastAutoFitKeyRef.current !== null) return;
                        onResolved({
                            lat: position.coords.latitude,
                            lng: position.coords.longitude,
                        });
                    },
                    async (error) => {
                        if (cancelled) return;
                        console.log('GPS Geolocation failed, trying IP...', error);
                        const coords = await fetchIpGeolocation(abortController.signal);
                        if (!cancelled && lastAutoFitKeyRef.current === null && coords) {
                            onResolved(coords);
                        }
                    }
                );
            }
        };

        fetchLocation();
        return () => {
            cancelled = true;
            abortController.abort();
        };
    }, [lastAutoFitKeyRef, onResolved]);
}
