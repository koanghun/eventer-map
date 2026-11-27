import { useEffect } from 'react';
import type { VenueDraftLocation } from '../store/useEventStore';

export function useVenueLocationPickerMode(
    setIsPickingVenueLocation: (picking: boolean) => void,
    setVenueDraftLocation: (location: VenueDraftLocation | null) => void
): void {
    useEffect(() => {
        setIsPickingVenueLocation(true);
        return () => {
            setIsPickingVenueLocation(false);
            setVenueDraftLocation(null);
        };
    }, [setIsPickingVenueLocation, setVenueDraftLocation]);
}
