import { OverlayViewF } from '@react-google-maps/api';
import { useTranslation } from 'react-i18next';
import UserAvatar from '../common/UserAvatar';
import { useMascotLocation } from '../../hooks/useMascotLocation';
import { useMovingOverlay } from '../../hooks/useMovingOverlay';
import { useRemainingMs } from '../../hooks/useRemainingMs';
import { getMascotPosition } from '../../lib/mascot';
import type { EventSummary, MascotLocation } from '../../api/generated/model';

const MOVE_INTERVAL_MS = 5000;

interface MascotMarkerProps {
    onSelectEvent: (event: EventSummary) => void;
}

export default function MascotMarker({ onSelectEvent }: MascotMarkerProps) {
    const location = useMascotLocation();
    if (!location) return null;
    return <MovingMascot location={location} onSelectEvent={onSelectEvent} />;
}

function MovingMascot({ location, onSelectEvent }: MascotMarkerProps & { location: MascotLocation }) {
    const { t } = useTranslation();
    const remainingMs = useRemainingMs(location.arrivesAt, MOVE_INTERVAL_MS);
    const { lat, lng } = getMascotPosition(location, remainingMs);
    const { initialPosition, onLoad } = useMovingOverlay(lat, lng);
    const { displayName: name, profileImageUrl, event } = location;
    const isMoving = remainingMs > 0;
    const label = event ? t(isMoving ? 'mascot.heading' : 'mascot.staying', { name, title: event.title }) : name;

    return (
        <OverlayViewF position={initialPosition} onLoad={onLoad} mapPaneName="overlayMouseTarget">
            {/* 이벤트 마커를 가리지 않도록 그 위쪽에 띄운다 */}
            <button
                type="button"
                title={label}
                aria-label={label}
                disabled={!event}
                onClick={(e) => {
                    e.stopPropagation();
                    // 지금 목록에 없는 이벤트일 수 있어, 지도를 옮기고 정보창을 띄울 좌표를 함께 넘긴다
                    if (event) onSelectEvent({ ...event, ...location.to });
                }}
                style={{ zIndex: 15_000 }}
                className="absolute bottom-6 left-0 -translate-x-1/2 rounded-full cursor-pointer disabled:cursor-default focus:outline-none focus-visible:ring-2 focus-visible:ring-primary"
            >
                <span className={`block ${isMoving ? 'mascot-walk' : 'mascot-peek'}`}>
                    <UserAvatar name={name} imageUrl={profileImageUrl} isBot className="w-11 h-11 text-lg shadow-lg" />
                </span>
            </button>
        </OverlayViewF>
    );
}
