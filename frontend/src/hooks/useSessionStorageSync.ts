import { useEffect } from 'react';

export function useSessionStorageSync(key: string, serializedValue: string | null): void {
    useEffect(() => {
        if (serializedValue === null) return;
        try {
            sessionStorage.setItem(key, serializedValue);
        } catch {
            // Ignore storage quota errors
        }
    }, [key, serializedValue]);
}
