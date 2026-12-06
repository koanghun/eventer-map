import { useEffect, useRef, useState } from 'react';

/**
 * requestAnimationFrame 기반 경과 시간(ms). playing일 때만 진행하고 durationMs에서 멈춘다.
 * 처음부터 다시 재생하려면 호출 컴포넌트를 key로 리마운트한다.
 */
export function useAnimationClock(playing: boolean, durationMs: number): number {
    const [elapsed, setElapsed] = useState(0);
    const elapsedRef = useRef(0);

    useEffect(() => {
        if (!playing) return;
        let frame = 0;
        let last = performance.now();
        const tick = (now: number) => {
            // rAF 타임스탬프는 프레임 시작 시각이라 effect 시점의 performance.now()보다 이를 수 있다.
            elapsedRef.current = Math.min(durationMs, elapsedRef.current + Math.max(0, now - last));
            last = now;
            setElapsed(elapsedRef.current);
            if (elapsedRef.current < durationMs) frame = requestAnimationFrame(tick);
        };
        frame = requestAnimationFrame(tick);
        return () => cancelAnimationFrame(frame);
    }, [playing, durationMs]);

    return Math.max(0, Math.min(elapsed, durationMs));
}
