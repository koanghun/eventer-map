import { useEffect } from 'react';

export function useAuthSessionRestore(restore: () => Promise<void>): void {
    useEffect(() => {
        void restore();
    }, [restore]);
}
