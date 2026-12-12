import { useTranslation } from 'react-i18next';
import { useMascotLocation } from '../../hooks/useMascotLocation';
import { useRemainingMs } from '../../hooks/useRemainingMs';
import { cn } from '../../lib/utils';
import type { MascotLocation } from '../../api/generated/model';

interface MascotEventBadgeProps {
    eventId?: string;
    className?: string;
}

/** 마스코트 봇이 머무는(또는 가고 있는) 이벤트에만 나오는 배지 */
export default function MascotEventBadge({ eventId, className }: MascotEventBadgeProps) {
    const location = useMascotLocation();
    if (!eventId || location?.event?.id !== eventId) return null;
    return <Badge location={location} className={className} />;
}

function Badge({ location, className }: { location: MascotLocation; className?: string }) {
    const { t } = useTranslation();
    const isMoving = useRemainingMs(location.arrivesAt) > 0;
    return (
        <span
            className={cn(
                'inline-flex items-center rounded-full bg-pink-100 px-2 py-0.5 text-[11px] font-semibold text-pink-700 dark:bg-pink-950 dark:text-pink-200',
                className,
            )}
        >
            {t(isMoving ? 'mascot.badgeHeading' : 'mascot.badgeStaying', { name: location.displayName })}
        </span>
    );
}
