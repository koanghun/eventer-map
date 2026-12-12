import { useCallback, useEffect, useRef, useState } from 'react';

type LatLng = { lat: number; lng: number };
// OverlayViewF의 오버레이는 draw()마다 자신의 position을 읽는다
type PositionedOverlay = google.maps.OverlayView & { position?: LatLng };

/**
 * 움직이는 오버레이의 좌표. OverlayViewF는 position이 바뀌면 DOM을 떼었다 붙여 포커스와 클릭이 끊기므로,
 * position prop은 처음 값으로 고정하고 이후에는 오버레이의 좌표만 바꿔 다시 그린다.
 */
export function useMovingOverlay(lat: number, lng: number) {
    const [initialPosition] = useState<LatLng>({ lat, lng });
    const overlayRef = useRef<PositionedOverlay | null>(null);

    const onLoad = useCallback((overlay: google.maps.OverlayView) => {
        overlayRef.current = overlay;
    }, []);

    useEffect(() => {
        const overlay = overlayRef.current;
        if (!overlay) return;
        overlay.position = { lat, lng };
        overlay.draw();
    }, [lat, lng]);

    return { initialPosition, onLoad };
}
