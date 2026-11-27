import { useEffect, useRef, type RefObject } from 'react';

export function useClickOutside(
    ref: RefObject<HTMLElement | null>,
    onClickOutside: () => void
): void {
    const handlerRef = useRef(onClickOutside);

    useEffect(() => {
        handlerRef.current = onClickOutside;
    }, [onClickOutside]);

    useEffect(() => {
        const handleMouseDown = (event: MouseEvent) => {
            if (ref.current && !ref.current.contains(event.target as Node)) {
                handlerRef.current();
            }
        };
        document.addEventListener('mousedown', handleMouseDown);
        return () => document.removeEventListener('mousedown', handleMouseDown);
    }, [ref]);
}
