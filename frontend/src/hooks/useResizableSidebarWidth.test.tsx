import { fireEvent, render, screen } from '@testing-library/react';
import '@testing-library/jest-dom';
import { useResizableSidebarWidth } from './useResizableSidebarWidth';

function Harness() {
    const { width, sidebarRef, handleProps } = useResizableSidebarWidth();
    return (
        <div data-testid="container">
            <div>
                <div ref={sidebarRef} data-testid="sidebar" data-width={width ?? 'default'} />
                <div role="separator" tabIndex={0} {...handleProps} />
            </div>
        </div>
    );
}

function mockLayout(sidebarWidth: number, containerWidth: number) {
    jest.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockReturnValue({ width: sidebarWidth } as DOMRect);
    jest.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(containerWidth);
}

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
        expect(screen.getByTestId('sidebar')).toHaveAttribute('data-width', 'default');
    });

    it('restores a stored width', () => {
        window.localStorage.setItem('sidebarWidth', '420');
        render(<Harness />);
        expect(screen.getByTestId('sidebar')).toHaveAttribute('data-width', '420');
    });

    it('resizes with arrow keys within min and 60% of the container, and persists the result', () => {
        mockLayout(300, 1000);
        render(<Harness />);
        const handle = screen.getByRole('separator');

        fireEvent.keyDown(handle, { key: 'ArrowRight' });
        expect(screen.getByTestId('sidebar')).toHaveAttribute('data-width', '316');
        expect(window.localStorage.getItem('sidebarWidth')).toBe('316');

        mockLayout(590, 1000);
        fireEvent.keyDown(handle, { key: 'ArrowRight' });
        expect(screen.getByTestId('sidebar')).toHaveAttribute('data-width', '600');

        mockLayout(285, 1000);
        fireEvent.keyDown(handle, { key: 'ArrowLeft' });
        expect(screen.getByTestId('sidebar')).toHaveAttribute('data-width', '280');
    });

    it('resets to the default width on double click', () => {
        window.localStorage.setItem('sidebarWidth', '420');
        render(<Harness />);
        fireEvent.doubleClick(screen.getByRole('separator'));
        expect(screen.getByTestId('sidebar')).toHaveAttribute('data-width', 'default');
        expect(window.localStorage.getItem('sidebarWidth')).toBeNull();
    });
});
