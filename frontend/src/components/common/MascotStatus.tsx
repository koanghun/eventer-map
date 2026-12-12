import { BookOpen, Coffee, Footprints, MapPin, Moon, Music, Sparkles, Store, type LucideIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { useLocation, useNavigate } from 'react-router-dom';
import type { Mascot, MascotLocation } from '../../api/generated/model';
import { useMascot } from '../../hooks/useMascot';
import { useNow } from '../../hooks/useNow';
import { getMascotActivity, getMascotPosition, type MascotActivity } from '../../lib/mascot';
import { useEventStore } from '../../store/useEventStore';
import { Popover, PopoverContent, PopoverTrigger } from '../ui/popover';
import UserAvatar from './UserAvatar';

/** 조회가 이보다 오래 실패하면 봇이 켜져 있다는 예전 응답을 믿지 않는다 (서버의 활동 판정 시간과 같음) */
const ACTIVE_TRUST_MS = 15 * 60 * 1000;

const FOCUS_ZOOM = 14;

const LOOKS: Record<MascotActivity, { icon: LucideIcon; animation: string }> = {
    heading: { icon: Footprints, animation: 'mascot-walk' },
    staying: { icon: MapPin, animation: 'mascot-sway' },
    active: { icon: Sparkles, animation: 'mascot-sway' },
    study: { icon: BookOpen, animation: 'mascot-nod' },
    job: { icon: Store, animation: 'mascot-walk' },
    live: { icon: Music, animation: 'mascot-cheer' },
    sleep: { icon: Moon, animation: 'mascot-sleep' },
    rest: { icon: Coffee, animation: 'mascot-sleep' },
};

/** 헤더에 나오는 마스코트 봇의 지금 상태. 누르면 문구가 나오고 지도가 마스코트가 있는 곳으로 간다. */
export default function MascotStatus() {
    const { mascot, location, updatedAt } = useMascot();
    if (!mascot) return null;
    return <Status mascot={mascot} location={location} updatedAt={updatedAt} />;
}

function Status({ mascot, location, updatedAt }: { mascot: Mascot; location?: MascotLocation; updatedAt: number }) {
    const { t } = useTranslation();
    const navigate = useNavigate();
    const { pathname } = useLocation();
    const focusMap = useEventStore((state) => state.focusMap);
    const now = useNow();
    const activity = getMascotActivity(mascot.isActive && now - updatedAt < ACTIVE_TRUST_MS, location, now);
    const { icon: Icon, animation } = LOOKS[activity];
    const name = mascot.displayName;
    const status = t(`mascot.status.${activity}`);
    const isOnTrip = activity === 'heading' || activity === 'staying';
    const label = isOnTrip
        ? t(`mascot.${activity}`, { name, title: location?.event?.title })
        : t('mascot.statusOf', { name, status });

    const handleClick = () => {
        if (!location) return;
        focusMap({ ...getMascotPosition(location, Date.parse(location.arrivesAt) - Date.now()), zoom: FOCUS_ZOOM });
        if (pathname !== '/') navigate('/');
    };

    return (
        <Popover>
            <PopoverTrigger asChild>
                <button
                    type="button"
                    onClick={handleClick}
                    title={label}
                    // 화면에 보이는 문구(status)가 접근성 이름에도 들어가야 음성 제어로 누를 수 있다
                    aria-label={isOnTrip ? `${status}: ${label}` : label}
                    className="shrink-0 hidden min-[360px]:inline-flex items-center gap-2 rounded-full p-0.5 md:pr-3 lg:pr-0.5 xl:pr-3 hover:bg-muted transition-colors focus:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                >
                    <span className="relative block">
                        <span className={`block ${animation}`}>
                            <UserAvatar name={name} imageUrl={mascot.profileImageUrl} isBot className="w-8 h-8 text-sm" />
                        </span>
                        <span className="absolute -bottom-1 -right-1 rounded-full border border-border bg-background p-0.5 text-pink-600 dark:text-pink-300">
                            <Icon className="w-3 h-3" aria-hidden="true" />
                        </span>
                    </span>
                    <span className="hidden md:inline lg:hidden xl:inline text-xs font-semibold whitespace-nowrap">{status}</span>
                </button>
            </PopoverTrigger>
            <PopoverContent align="end" className="w-auto max-w-[16rem] p-3 text-sm break-words">
                {label}
            </PopoverContent>
        </Popover>
    );
}
