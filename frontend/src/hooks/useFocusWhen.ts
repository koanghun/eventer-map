import { useEffect, type RefObject } from 'react';

export function useFocusWhen(ref: RefObject<HTMLElement | null>, shouldFocus: boolean): void {
    useEffect(() => {
        if (shouldFocus) {
            ref.current?.focus();
        }
    }, [ref, shouldFocus]);
}
