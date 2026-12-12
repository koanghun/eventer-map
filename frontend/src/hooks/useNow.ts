import { useEffect, useState } from 'react';

/** tickMs마다 갱신되는 현재 시각(ms) */
export function useNow(tickMs = 30_000): number {
    const [now, setNow] = useState(() => Date.now());

    useEffect(() => {
        const id = setInterval(() => setNow(Date.now()), tickMs);
        return () => clearInterval(id);
    }, [tickMs]);

    return now;
}
