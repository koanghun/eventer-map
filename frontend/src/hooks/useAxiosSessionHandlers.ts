import { useEffect } from 'react';
import { setSessionHandlers } from '../lib/axios';

export function useAxiosSessionHandlers(refresh: () => Promise<string>, onExpired: () => void): void {
    useEffect(() => {
        setSessionHandlers({ refresh, onExpired });
        return () => setSessionHandlers(null);
    }, [refresh, onExpired]);
}
