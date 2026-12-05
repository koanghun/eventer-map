import { act, fireEvent, render, screen } from '@testing-library/react';
import '@testing-library/jest-dom';
import { useResizableSidebarWidth } from './useResizableSidebarWidth';

function Harness() {
    const { width, sidebarRef, handleProps } = useResizableSidebarWidth();
    return (
        // 실제 레이아웃처럼 좌우 패딩(24px)이 있는 컨테이너 → md:contents 래퍼 → 사이드바 구조
        <div style={{ paddingLeft: '24px', paddingRight: '24px' }}>
            <div>
                <div ref={sidebarRef} data-testid="sidebar" data-width={width ?? 'default'} />
                <div aria-label="resize" {...handleProps} />
            </div>
        </div>
    );
}

// 컨테이너 clientWidth는 패딩 포함 1048px → content box 1000px → 상한 600px
function mockLayout(sidebarWidth: number, containerClientWidth = 1048) {
    jest.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockReturnValue({ width: sidebarWidth } as DOMRect);
    jest.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(containerClientWidth);
}

// jsdom에는 PointerEvent가 없어 fireEvent가 pointerId를 버리므로 최소 구현을 둔다.
class TestPointerEvent extends MouseEvent {
    pointerId: number;
    constructor(type: string, init: PointerEventInit = {}) {
        super(type, init);
        this.pointerId = init.pointerId ?? 0;
    }
}

const POINTER_CAPTURE_METHODS = ['setPointerCapture', 'hasPointerCapture', 'releasePointerCapture'] as const;

// jest.spyOn은 jsdom에 없는 속성을 감쌀 수 없으므로 직접 정의하고 restorePointerCapture에서 제거한다.
function stubPointerCapture() {
    const captured = new Set<number>();
    Object.defineProperty(window, 'PointerEvent', { configurable: true, writable: true, value: TestPointerEvent });
    Object.assign(HTMLElement.prototype, {
        setPointerCapture: jest.fn((id: number) => captured.add(id)),
        hasPointerCapture: jest.fn((id: number) => captured.has(id)),
        releasePointerCapture: jest.fn((id: number) => captured.delete(id)),
    });
}

function restorePointerCapture() {
    for (const method of POINTER_CAPTURE_METHODS) {
        delete (HTMLElement.prototype as Partial<HTMLElement>)[method];
    }
    Reflect.deleteProperty(window, 'PointerEvent');
}

const sidebar = () => screen.getByTestId('sidebar');
const handle = () => screen.getByRole('separator');

describe('useResizableSidebarWidth', () => {
    beforeEach(() => {
        window.localStorage.clear();
    });

    afterEach(() => {
        jest.restoreAllMocks();
    });

    it('uses the CSS default width when nothing is stored, and ignores invalid stored values', () => {
        window.localStorage.setItem('sidebarWidth', '10');
        render(<Harness />);
        expect(sidebar()).toHaveAttribute('data-width', 'default');
    });

    it('restores a stored width', () => {
        window.localStorage.setItem('sidebarWidth', '420');
        render(<Harness />);
        expect(sidebar()).toHaveAttribute('data-width', '420');
    });

    it('resizes with arrow keys between the minimum and 60% of the padded container content box', () => {
        mockLayout(300);
        render(<Harness />);

        fireEvent.keyDown(handle(), { key: 'ArrowRight' });
        expect(sidebar()).toHaveAttribute('data-width', '316');
        expect(window.localStorage.getItem('sidebarWidth')).toBe('316');

        mockLayout(590);
        fireEvent.keyDown(handle(), { key: 'ArrowRight' });
        expect(sidebar()).toHaveAttribute('data-width', '600');

        mockLayout(285);
        fireEvent.keyDown(handle(), { key: 'ArrowLeft' });
        expect(sidebar()).toHaveAttribute('data-width', '280');
    });

    it('jumps to the minimum and maximum with Home and End', () => {
        mockLayout(400);
        render(<Harness />);

        fireEvent.keyDown(handle(), { key: 'End' });
        expect(sidebar()).toHaveAttribute('data-width', '600');
        expect(window.localStorage.getItem('sidebarWidth')).toBe('600');

        fireEvent.keyDown(handle(), { key: 'Home' });
        expect(sidebar()).toHaveAttribute('data-width', '280');
        expect(window.localStorage.getItem('sidebarWidth')).toBe('280');
    });

    it('ignores unrelated keys', () => {
        mockLayout(400);
        render(<Harness />);
        fireEvent.keyDown(handle(), { key: 'Enter' });
        expect(sidebar()).toHaveAttribute('data-width', 'default');
        expect(window.localStorage.getItem('sidebarWidth')).toBeNull();
    });

    it('resets to the default width on double click', () => {
        window.localStorage.setItem('sidebarWidth', '420');
        render(<Harness />);
        fireEvent.doubleClick(handle());
        expect(sidebar()).toHaveAttribute('data-width', 'default');
        expect(window.localStorage.getItem('sidebarWidth')).toBeNull();
    });

    describe('pointer drag', () => {
        beforeEach(stubPointerCapture);
        afterEach(restorePointerCapture);

        it('follows the pointer, clamps to the content-box maximum, and persists on release', () => {
            mockLayout(300);
            render(<Harness />);

            fireEvent.pointerDown(handle(), { button: 0, pointerId: 1, clientX: 300 });
            expect(handle().setPointerCapture).toHaveBeenCalledWith(1);

            fireEvent.pointerMove(handle(), { pointerId: 1, clientX: 400 });
            expect(sidebar()).toHaveAttribute('data-width', '400');
            expect(window.localStorage.getItem('sidebarWidth')).toBeNull();

            fireEvent.pointerMove(handle(), { pointerId: 1, clientX: 2000 });
            expect(sidebar()).toHaveAttribute('data-width', '600');

            mockLayout(600);
            fireEvent.pointerUp(handle(), { pointerId: 1, clientX: 2000 });
            expect(handle().releasePointerCapture).toHaveBeenCalledWith(1);
            expect(sidebar()).toHaveAttribute('data-width', '600');
            expect(window.localStorage.getItem('sidebarWidth')).toBe('600');

            fireEvent.pointerMove(handle(), { pointerId: 1, clientX: 100 });
            expect(sidebar()).toHaveAttribute('data-width', '600');
        });

        it('ignores non-primary buttons', () => {
            mockLayout(300);
            render(<Harness />);

            fireEvent.pointerDown(handle(), { button: 2, pointerId: 1, clientX: 300 });
            fireEvent.pointerMove(handle(), { pointerId: 1, clientX: 400 });
            expect(handle().setPointerCapture).not.toHaveBeenCalled();
            expect(sidebar()).toHaveAttribute('data-width', 'default');
        });
    });

    describe('separator ARIA values', () => {
        it('always exposes numeric aria-valuenow/max, even at the default width', () => {
            render(<Harness />);
            expect(handle()).toHaveAttribute('aria-valuemin', '280');
            expect(handle()).toHaveAttribute('aria-valuenow', '280');
            expect(handle()).toHaveAttribute('aria-valuemax', '280');
        });

        it('measures the rendered width on focus and after resizing when ResizeObserver is unavailable', () => {
            mockLayout(350);
            render(<Harness />);

            fireEvent.focus(handle());
            expect(handle()).toHaveAttribute('aria-valuenow', '350');
            expect(handle()).toHaveAttribute('aria-valuemax', '600');

            fireEvent.keyDown(handle(), { key: 'ArrowRight' });
            expect(handle()).toHaveAttribute('aria-valuenow', '366');
        });

        it('reports the rendered width and current maximum measured by ResizeObserver', () => {
            let notify: () => void = () => {};
            class MockResizeObserver {
                constructor(cb: () => void) {
                    notify = cb;
                }
                observe() {}
                disconnect() {}
            }
            const original = window.ResizeObserver;
            window.ResizeObserver = MockResizeObserver as unknown as typeof ResizeObserver;
            try {
                mockLayout(350);
                render(<Harness />);
                act(() => notify());
                expect(handle()).toHaveAttribute('aria-valuenow', '350');
                expect(handle()).toHaveAttribute('aria-valuemax', '600');
            } finally {
                window.ResizeObserver = original;
            }
        });
    });
});
