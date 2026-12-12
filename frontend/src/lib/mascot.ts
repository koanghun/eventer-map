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
