import { useEffect, useRef, useState, type KeyboardEvent, type PointerEvent } from 'react';

const STORAGE_KEY = 'sidebarWidth';
export const SIDEBAR_MIN_WIDTH = 280;
// 지도 영역이 사이드바보다 좁아지지 않도록 컨테이너 대비 최대 비율을 제한한다 (CSS clamp의 60%와 동일).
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

// 사이드바 → (md:contents 래퍼) → 패딩이 있는 flex 컨테이너. CSS의 % 너비는 이 컨테이너의 content box 기준이다.
function getLayoutContainer(sidebar: HTMLElement | null): HTMLElement | null {
    return sidebar?.parentElement?.parentElement ?? null;
}

function getMaxWidth(sidebar: HTMLElement | null): number {
    const container = getLayoutContainer(sidebar);
    if (!container) return Infinity;
    const style = window.getComputedStyle(container);
    const contentWidth =
        container.clientWidth - (parseFloat(style.paddingLeft) || 0) - (parseFloat(style.paddingRight) || 0);
    return Math.max(SIDEBAR_MIN_WIDTH, Math.floor(contentWidth * SIDEBAR_MAX_RATIO));
}

function getRenderedWidth(sidebar: HTMLElement | null): number {
    return Math.round(sidebar?.getBoundingClientRect().width ?? SIDEBAR_MIN_WIDTH);
}

/**
 * md 이상 레이아웃에서 좌측 사이드바 너비를 드래그/키보드로 조절한다.
 * width가 null이면 CSS 기본값(20%)을 사용하며, 화면 크기 변화에 대한 상·하한은 CSS clamp가 보장한다.
 */
export function useResizableSidebarWidth() {
    const [width, setWidth] = useState<number | null>(readStoredWidth);
    const [metrics, setMetrics] = useState<{ now: number; max: number } | null>(null);
    const sidebarRef = useRef<HTMLDivElement>(null);
    const dragRef = useRef<{ startX: number; startWidth: number } | null>(null);

    // 보조기술에 실제 렌더 폭과 현재 상한을 알리기 위해 사이드바/컨테이너 크기 변화를 추적한다.
    useEffect(() => {
        const sidebar = sidebarRef.current;
        const container = getLayoutContainer(sidebar);
        if (!sidebar || !container || typeof ResizeObserver === 'undefined') return;
        const observer = new ResizeObserver(() => {
            setMetrics({ now: getRenderedWidth(sidebar), max: getMaxWidth(sidebar) });
        });
        observer.observe(sidebar);
        observer.observe(container);
        return () => observer.disconnect();
    }, []);

    const clamp = (next: number) =>
        Math.round(Math.max(SIDEBAR_MIN_WIDTH, Math.min(next, getMaxWidth(sidebarRef.current))));

    const measure = () => {
        const sidebar = sidebarRef.current;
        setMetrics({ now: getRenderedWidth(sidebar), max: getMaxWidth(sidebar) });
    };

    const commit = (next: number | null) => {
        setWidth(next);
        storeWidth(next);
        // ResizeObserver가 없는 환경에서도 보조기술에 알릴 값을 최신으로 유지한다 (기본값 복귀는 렌더 후 폭을 알 수 없으므로 측정 생략).
        if (next !== null) setMetrics({ now: next, max: getMaxWidth(sidebarRef.current) });
    };

    const onPointerDown = (e: PointerEvent<HTMLDivElement>) => {
        if (e.button !== 0) return;
        e.preventDefault();
        e.currentTarget.setPointerCapture(e.pointerId);
        dragRef.current = { startX: e.clientX, startWidth: getRenderedWidth(sidebarRef.current) };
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
        commit(clamp(getRenderedWidth(sidebarRef.current)));
    };

    const onKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
        const current = getRenderedWidth(sidebarRef.current);
        const target =
            e.key === 'ArrowLeft' ? current - KEYBOARD_STEP
            : e.key === 'ArrowRight' ? current + KEYBOARD_STEP
            : e.key === 'Home' ? SIDEBAR_MIN_WIDTH
            : e.key === 'End' ? getMaxWidth(sidebarRef.current)
            : null;
        if (target === null) return;
        e.preventDefault();
        commit(clamp(target));
    };

    const valueNow = metrics?.now ?? width ?? SIDEBAR_MIN_WIDTH;

    return {
        width,
        sidebarRef,
        handleProps: {
            role: 'separator',
            'aria-orientation': 'vertical',
            'aria-valuemin': SIDEBAR_MIN_WIDTH,
            'aria-valuemax': Math.max(metrics?.max ?? valueNow, valueNow),
            'aria-valuenow': valueNow,
            tabIndex: 0,
            onPointerDown,
            onPointerMove,
            onPointerUp: endDrag,
            onPointerCancel: endDrag,
            onKeyDown,
            onFocus: measure,
            onDoubleClick: () => commit(null),
        } as const,
    };
}
