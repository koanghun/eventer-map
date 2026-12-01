import { useEffect, useState } from 'react';

/**
 * 만료 시각까지 남은 시간(ms). tickMs마다 갱신되며 만료되면 0이 된다.
 */
export function useRemainingMs(expiresAt: string | null | undefined, tickMs = 30_000): number {
    const target = expiresAt ? Date.parse(expiresAt) : NaN;
    const [now, setNow] = useState(() => Date.now());

    useEffect(() => {
        if (!Number.isFinite(target)) return;
        setNow(Date.now());
        const id = setInterval(() => setNow(Date.now()), tickMs);
        return () => clearInterval(id);
    }, [target, tickMs]);

    return Number.isFinite(target) ? Math.max(0, target - now) : 0;
}
