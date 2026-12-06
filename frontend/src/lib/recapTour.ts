// 리캡 지도 애니메이션과 GIF가 같은 움직임을 보이도록 공유하는 이동 계산.
// 좌표는 [위도, 경도] 또는 [x, y] 어느 쪽이든 2차원 쌍이면 된다.
export type TourPoint = [number, number];

export function easeInOut(x: number): number {
    return x < 0.5 ? 2 * x * x : 1 - (-2 * x + 2) ** 2 / 2;
}

/** step번째 정류장을 향해 progress(0~1, 선형)만큼 이동한 아바타 위치. 첫 정류장에서는 이동하지 않는다. */
export function tourPosition(points: TourPoint[], step: number, progress: number): TourPoint {
    const to = points[step];
    if (step === 0) return to;
    const from = points[step - 1];
    const t = easeInOut(Math.min(1, Math.max(0, progress)));
    return [from[0] + (to[0] - from[0]) * t, from[1] + (to[1] - from[1]) * t];
}

/** 지나온 경로: 도착한 정류장들 + 현재 아바타 위치. */
export function tourPath(points: TourPoint[], step: number, progress: number): TourPoint[] {
    return [...points.slice(0, step), tourPosition(points, step, progress)];
}

/** 방문 표시를 그릴 정류장 수 (현재 정류장은 도착한 뒤부터 표시). */
export function visitedCount(step: number, progress: number): number {
    return step + (step === 0 || progress >= 1 ? 1 : 0);
}
