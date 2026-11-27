import { useRef } from 'react';
import { fireEvent, render, screen } from '@testing-library/react';
import '@testing-library/jest-dom';
import { useClickOutside } from './useClickOutside';

function ClickOutsideHarness({ onOutside }: { onOutside: () => void }) {
    const boxRef = useRef<HTMLDivElement>(null);
    useClickOutside(boxRef, onOutside);

    return (
        <div>
            <div data-testid="inside" ref={boxRef}>
                <button type="button">inside-btn</button>
            </div>
            <button type="button">outside-btn</button>
        </div>
    );
}

describe('useClickOutside', () => {
    it('invokes latest callback only on mousedown outside target ref and removes listener on unmount', () => {
        const firstHandler = jest.fn();
        const secondHandler = jest.fn();

        const { rerender, unmount } = render(<ClickOutsideHarness onOutside={firstHandler} />);

        fireEvent.mouseDown(screen.getByRole('button', { name: 'inside-btn' }));
        expect(firstHandler).not.toHaveBeenCalled();

        fireEvent.mouseDown(screen.getByRole('button', { name: 'outside-btn' }));
        expect(firstHandler).toHaveBeenCalledTimes(1);

        rerender(<ClickOutsideHarness onOutside={secondHandler} />);
        fireEvent.mouseDown(screen.getByRole('button', { name: 'outside-btn' }));
        expect(firstHandler).toHaveBeenCalledTimes(1);
        expect(secondHandler).toHaveBeenCalledTimes(1);

        unmount();
        fireEvent.mouseDown(document.body);
        expect(secondHandler).toHaveBeenCalledTimes(1);
    });
});
