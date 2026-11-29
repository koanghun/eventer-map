import { useMemo, type ReactNode } from 'react';
import { OverlayViewF } from '@react-google-maps/api';

interface LatLngOverlayProps {
    lat: number;
    lng: number;
    mapPaneName: keyof google.maps.MapPanes;
    children: ReactNode;
}

/**
 * OverlayViewF는 draw()에서 DOM 위치를 동기 갱신하지만, position 참조가 바뀌면 오버레이를 재생성한다.
 * 좌표 값 기준으로 position을 메모해 재렌더/재조회 시 재생성(깜빡임)을 막는다.
 */
export default function LatLngOverlay({ lat, lng, mapPaneName, children }: LatLngOverlayProps) {
    const position = useMemo(() => ({ lat, lng }), [lat, lng]);
    return (
        <OverlayViewF position={position} mapPaneName={mapPaneName}>
            {children}
        </OverlayViewF>
    );
}
