import { useRef, useState, type KeyboardEvent, type PointerEvent } from 'react';

const STORAGE_KEY = 'sidebarWidth';
export const SIDEBAR_MIN_WIDTH = 280;
// 지도 영역이 사이드바보다 좁아지지 않도록 컨테이너 대비 최대 비율을 제한한다.
const SIDEBAR_MAX_RATIO = 0.6;
const KEYBOARD_STEP = 16;

function readStoredWidth(): number | null {
    try {
        const raw = window.localStorage.getItem(STORAGE_KEY);
        const value = raw === null ? NaN : Number(raw);
        return Number.isFinite(value) && value >= SIDEBAR_MIN_WIDTH ? value : null;
    } catch {
        return null;
    }
}

function storeWidth(width: number | null): void {
    try {
        if (width === null) window.localStorage.removeItem(STORAGE_KEY);
        else window.localStorage.setItem(STORAGE_KEY, String(width));
    } catch {
        // 저장 실패(프라이빗 모드 등)는 무시하고 현재 세션에서만 유지한다.
    }
}

/**
 * md 이상 레이아웃에서 좌측 사이드바 너비를 드래그/키보드로 조절한다.
 * width가 null이면 CSS 기본값(20%)을 사용하며, 화면 크기 변화에 대한 상·하한은 CSS clamp가 보장한다.
 */
export function useResizableSidebarWidth() {
    const [width, setWidth] = useState<number | null>(readStoredWidth);
    const sidebarRef = useRef<HTMLDivElement>(null);
    const dragRef = useRef<{ startX: number; startWidth: number } | null>(null);

    const clamp = (next: number) => {
        const container = sidebarRef.current?.parentElement?.parentElement;
        const max = container ? container.clientWidth * SIDEBAR_MAX_RATIO : Infinity;
        return Math.round(Math.max(SIDEBAR_MIN_WIDTH, Math.min(next, max)));
    };

    const currentWidth = () => sidebarRef.current?.getBoundingClientRect().width ?? SIDEBAR_MIN_WIDTH;

    const onPointerDown = (e: PointerEvent<HTMLDivElement>) => {
        if (e.button !== 0) return;
        e.preventDefault();
        e.currentTarget.setPointerCapture(e.pointerId);
        dragRef.current = { startX: e.clientX, startWidth: currentWidth() };
    };

    const onPointerMove = (e: PointerEvent<HTMLDivElement>) => {
        const drag = dragRef.current;
        if (!drag) return;
        setWidth(clamp(drag.startWidth + e.clientX - drag.startX));
    };

    const endDrag = (e: PointerEvent<HTMLDivElement>) => {
        if (!dragRef.current) return;
        dragRef.current = null;
        if (e.currentTarget.hasPointerCapture(e.pointerId)) {
            e.currentTarget.releasePointerCapture(e.pointerId);
        }
        storeWidth(clamp(currentWidth()));
    };

    const onKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
        const delta = e.key === 'ArrowLeft' ? -KEYBOARD_STEP : e.key === 'ArrowRight' ? KEYBOARD_STEP : 0;
        if (delta === 0) return;
        e.preventDefault();
        const next = clamp(currentWidth() + delta);
        setWidth(next);
        storeWidth(next);
    };

    const onDoubleClick = () => {
        setWidth(null);
        storeWidth(null);
    };

    return {
        width,
        sidebarRef,
        handleProps: {
            onPointerDown,
            onPointerMove,
            onPointerUp: endDrag,
            onPointerCancel: endDrag,
            onKeyDown,
            onDoubleClick,
        },
    };
}
