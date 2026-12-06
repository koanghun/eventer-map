import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { GoogleMap, MarkerF, PolylineF } from '@react-google-maps/api';
import { Pause, Play, RotateCcw } from 'lucide-react';
import type { RecapTimelineEvent } from '../../api/generated/model';
import { Button } from '../ui/button';
import { useTheme } from '../../context/ThemeContext';
import { useAnimationClock } from '../../hooks/useAnimationClock';
import { baseMapStyles, darkMapStyles } from '../map/mapStyles';
import { formatLocalizedDate } from '../../lib/utils';
import { type TourPoint, tourPath, visitedCount } from '../../lib/recapTour';

const TRAVEL_MS = 700;
const DWELL_MS = 600;
const STEP_MS = TRAVEL_MS + DWELL_MS;
const PRIMARY_COLOR = '#f97316';
const SINGLE_SPOT_ZOOM = 14;
const MAX_FIT_ZOOM = 15;

interface RecapTourProps {
    /** 좌표가 있는 참가 이벤트 (시작 시각순, 1개 이상) */
    events: RecapTimelineEvent[];
    avatarInitial: string;
    onReplay: () => void;
}

function toLatLng([lat, lng]: TourPoint): google.maps.LatLngLiteral {
    return { lat, lng };
}

/** 이벤터(유저 아바타)가 1월부터 12월까지 참가한 이벤트 공연장을 순서대로 이동하는 지도 애니메이션. */
export default function RecapTour({ events, avatarInitial, onReplay }: RecapTourProps) {
    const { t, i18n } = useTranslation();
    const { theme } = useTheme();
    const [map, setMap] = useState<google.maps.Map | null>(null);
    const [playing, setPlaying] = useState(
        () => !(typeof window.matchMedia === 'function' && window.matchMedia('(prefers-reduced-motion: reduce)').matches)
    );

    const points: TourPoint[] = events.map((e) => [e.latitude ?? 0, e.longitude ?? 0]);
    const durationMs = points.length * STEP_MS;
    const elapsed = useAnimationClock(playing, durationMs);
    const finished = elapsed >= durationMs;

    const step = Math.max(0, Math.min(points.length - 1, Math.floor(elapsed / STEP_MS)));
    const progress = (elapsed - step * STEP_MS) / TRAVEL_MS;
    const path = tourPath(points, step, progress).map(toLatLng);
    const position = path[path.length - 1];
    const current = events[step];

    const handleLoad = (loaded: google.maps.Map) => {
        // 한 곳만 갔으면 bounds가 점이 되어 fitBounds가 최대 줌으로 들어가므로 고정 줌으로 보여준다.
        const uniqueSpots = new Set(points.map((p) => p.join(',')));
        if (uniqueSpots.size === 1) {
            loaded.setCenter(toLatLng(points[0]));
            loaded.setZoom(SINGLE_SPOT_ZOOM);
        } else {
            const bounds = new google.maps.LatLngBounds();
            points.forEach((p) => bounds.extend(toLatLng(p)));
            loaded.fitBounds(bounds, 48);
            google.maps.event.addListenerOnce(loaded, 'idle', () => {
                if ((loaded.getZoom() ?? 0) > MAX_FIT_ZOOM) loaded.setZoom(MAX_FIT_ZOOM);
            });
        }
        setMap(loaded);
    };

    return (
        <div className="relative h-64 sm:h-80 overflow-hidden rounded-xl border border-border">
            <GoogleMap
                mapContainerStyle={{ width: '100%', height: '100%' }}
                center={toLatLng(points[0])}
                zoom={SINGLE_SPOT_ZOOM}
                onLoad={handleLoad}
                onUnmount={() => setMap(null)}
                options={{
                    disableDefaultUI: true,
                    zoomControl: true,
                    gestureHandling: 'cooperative',
                    styles: [...baseMapStyles, ...(theme === 'dark' ? darkMapStyles : [])],
                }}
            >
                {map && (
                    <>
                        <PolylineF
                            path={path}
                            options={{ strokeColor: PRIMARY_COLOR, strokeOpacity: 0.8, strokeWeight: 3, geodesic: true }}
                        />
                        {points.slice(0, visitedCount(step, progress)).map((p, i) => (
                            <MarkerF
                                key={events[i].eventId}
                                position={toLatLng(p)}
                                icon={{
                                    path: google.maps.SymbolPath.CIRCLE,
                                    scale: 5,
                                    fillColor: PRIMARY_COLOR,
                                    fillOpacity: 0.9,
                                    strokeColor: '#ffffff',
                                    strokeWeight: 1.5,
                                }}
                                title={events[i].venueName ?? events[i].title}
                            />
                        ))}
                        <MarkerF
                            position={position}
                            zIndex={1000}
                            label={{ text: avatarInitial, color: '#ffffff', fontWeight: '700', fontSize: '13px' }}
                            icon={{
                                path: google.maps.SymbolPath.CIRCLE,
                                scale: 13,
                                fillColor: PRIMARY_COLOR,
                                fillOpacity: 1,
                                strokeColor: '#ffffff',
                                strokeWeight: 3,
                            }}
                        />
                    </>
                )}
            </GoogleMap>

            <div className="pointer-events-none absolute left-2 top-2 max-w-[75%] rounded-lg bg-background/90 px-3 py-2 shadow-md">
                <p className="text-xs font-semibold text-primary tabular-nums">
                    {formatLocalizedDate({ startTime: current.startTime }, i18n.language, false)}
                    <span className="ml-2 text-muted-foreground">{step + 1} / {events.length}</span>
                </p>
                <p className="truncate text-sm font-semibold" title={current.title}>{current.title}</p>
                {current.venueName && <p className="truncate text-xs text-muted-foreground">{current.venueName}</p>}
            </div>

            <div className="absolute bottom-8 left-2 flex gap-1">
                {finished ? (
                    <Button size="sm" variant="secondary" className="h-8 shadow-md" onClick={onReplay}>
                        <RotateCcw className="mr-1 h-3.5 w-3.5" />
                        {t('recap.replay')}
                    </Button>
                ) : (
                    <Button size="sm" variant="secondary" className="h-8 shadow-md" onClick={() => setPlaying(!playing)}>
                        {playing ? <Pause className="mr-1 h-3.5 w-3.5" /> : <Play className="mr-1 h-3.5 w-3.5" />}
                        {playing ? t('recap.pause') : t('recap.play')}
                    </Button>
                )}
            </div>
        </div>
    );
}
