import type { EventSummary } from '../api/generated/model';

/** 한 번에 꺾을 수 있는 최대 개수 (백엔드 MaxUltraOrangePerUse와 동일) */
export const MAX_ULTRA_ORANGE_PER_USE = 100;
/** UO 1개당 효과 연장 시간(분) (백엔드 UltraOrangeMinutesPerUnit과 동일) */
export const ULTRA_ORANGE_MINUTES_PER_UNIT = 10;

/** 꺾을 개수에 따른 효과 연장 시간 */
export function getUltraOrangeDuration(amount: number): { hours: number; minutes: number } {
    const total = Math.max(0, amount) * ULTRA_ORANGE_MINUTES_PER_UNIT;
    return { hours: Math.floor(total / 60), minutes: total % 60 };
}

type UltraOrangeFields = Pick<EventSummary, 'ultraOrangeCount' | 'ultraOrangeExpiresAt'>;
type PriorityFields = UltraOrangeFields & Pick<EventSummary, 'attendeeCount' | 'startTime'>;

/** 효과 중인 UO 개수. 서버 재조회 전이라도 만료 시각이 지났으면 0으로 본다. */
export function getUltraOrangeCount(event: UltraOrangeFields | null | undefined, now: number = Date.now()): number {
    const count = Math.max(0, event?.ultraOrangeCount ?? 0);
    if (count === 0) return 0;
    const expiresAt = event?.ultraOrangeExpiresAt ? Date.parse(event.ultraOrangeExpiresAt) : NaN;
    if (Number.isFinite(expiresAt) && expiresAt <= now) return 0;
    return count;
}

/**
 * 지도 대표 이벤트 우선순위: 울트라 오렌지 개수 → 참가자 수 → 시작 시각 빠른 순
 */
export function compareEventPriority(a: PriorityFields, b: PriorityFields): number {
    const orangeDiff = getUltraOrangeCount(b) - getUltraOrangeCount(a);
    if (orangeDiff !== 0) return orangeDiff;
    const attendeeDiff = (b.attendeeCount ?? 0) - (a.attendeeCount ?? 0);
    if (attendeeDiff !== 0) return attendeeDiff;
    const timeA = a.startTime ? new Date(a.startTime).getTime() : 0;
    const timeB = b.startTime ? new Date(b.startTime).getTime() : 0;
    return timeA - timeB;
}

/**
 * 꺾은 개수에 따른 빛 세기(0~1). 로그 스케일이라 1개도 눈에 띄고 100개에서 최대치.
 */
export function getUltraOrangeIntensity(count: number): number {
    if (count <= 0) return 0;
    return Math.min(1, 0.15 + Math.log10(count) / 2 * 0.85);
}

/** 마커 광채 스타일 (밝은 주황색) */
export function getUltraOrangeGlowStyle(count: number): { boxShadow: string } | undefined {
    const intensity = getUltraOrangeIntensity(count);
    if (intensity === 0) return undefined;
    const blur = Math.round(8 + 28 * intensity);
    const spread = Math.round(2 + 10 * intensity);
    const alpha = (0.55 + 0.4 * intensity).toFixed(2);
    return {
        boxShadow: `0 0 ${blur}px ${spread}px rgba(255, 140, 0, ${alpha}), 0 0 ${Math.round(blur / 2)}px rgba(255, 214, 102, ${alpha})`,
    };
}

/** 겹칠 때 울트라 오렌지가 많은 마커가 위로 오도록 하는 z-index (선택 마커보다는 아래) */
export function getUltraOrangeZIndex(count: number): number | undefined {
    if (count <= 0) return undefined;
    return 100 + Math.min(count, 9_999);
}
