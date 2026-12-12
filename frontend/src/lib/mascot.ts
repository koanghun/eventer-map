import type { MascotLocation } from '../api/generated/model';

/** 도착까지 remainingMs 남았을 때 마스코트의 지도 위 지점 (출발지→목적지 등속 이동) */
export function getMascotPosition(location: MascotLocation, remainingMs: number): { lat: number; lng: number } {
    const { from, to, departedAt, arrivesAt } = location;
    const total = Date.parse(arrivesAt) - Date.parse(departedAt);
    const progress = total > 0 ? Math.min(1, Math.max(0, 1 - remainingMs / total)) : 1;
    // 날짜 변경선을 넘을 때도 가까운 쪽으로 간다
    const deltaLng = ((to.longitude - from.longitude + 540) % 360) - 180;
    const lng = from.longitude + deltaLng * progress;
    return {
        lat: from.latitude + (to.latitude - from.latitude) * progress,
        lng: ((lng + 540) % 360) - 180,
    };
}

export type MascotActivity = 'heading' | 'staying' | 'active' | 'study' | 'job' | 'live' | 'sleep' | 'rest';

const JST_OFFSET_MS = 9 * 60 * 60 * 1000;

/** 헤더에 표시할 마스코트의 활동. 봇이 꺼져 있으면 일본 시간의 생활 시간표를 따른다. */
export function getMascotActivity(isActive: boolean, location: MascotLocation | undefined, now: number): MascotActivity {
    if (isActive) {
        if (!location?.event) return 'active';
        return now < Date.parse(location.arrivesAt) ? 'heading' : 'staying';
    }
    const jst = new Date(now + JST_OFFSET_MS);
    const hour = jst.getUTCHours();
    const isWeekend = jst.getUTCDay() === 0 || jst.getUTCDay() === 6;
    if (hour >= 21 || hour < 7) return 'sleep';
    if (hour >= 16) return isWeekend ? 'live' : 'job';
    if (hour >= 8 && !isWeekend) return 'study';
    return 'rest';
}
