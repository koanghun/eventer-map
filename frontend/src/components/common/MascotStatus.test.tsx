import { act, fireEvent, render, screen } from '@testing-library/react';
import '@testing-library/jest-dom';
import i18n from '../../i18n/config';
import type { MascotLocationResponse } from '../../api/generated/model';
import MascotStatus from './MascotStatus';

let mockData: MascotLocationResponse;
let mockUpdatedAt: number | undefined; // undefined = 방금 조회함

jest.mock('../../hooks/useMascot', () => ({ useMascot: () => ({ ...mockData, updatedAt: mockUpdatedAt ?? Date.now() }) }));

const location = {
    from: { latitude: 35, longitude: 139 },
    to: { latitude: 37, longitude: 141 },
    departedAt: '2026-12-11T10:00:00Z',
    arrivesAt: '2026-12-11T11:30:00Z',
    displayName: 'イベマちゃん',
    event: { id: 'evt-1', title: 'Big Show' },
};

describe('MascotStatus', () => {
    beforeAll(async () => {
        await i18n.changeLanguage('en');
    });
    beforeEach(() => {
        mockUpdatedAt = undefined;
        // 금요일 20:00 JST
        jest.useFakeTimers().setSystemTime(Date.parse('2026-12-11T11:00:00Z'));
    });
    afterEach(() => {
        jest.useRealTimers();
    });

    it('shows the trip while the bot is running', () => {
        mockData = { mascot: { displayName: 'イベマちゃん', isActive: true }, location };
        const { rerender } = render(<MascotStatus />);
        expect(screen.getByRole('button', { name: 'On the way: イベマちゃん is on the way to "Big Show"' })).toHaveTextContent('On the way');

        act(() => {
            jest.advanceTimersByTime(31 * 60 * 1000);
        });
        rerender(<MascotStatus />); // 그사이 다시 조회함
        expect(screen.getByRole('button', { name: 'At an event: イベマちゃん is near "Big Show"' })).toHaveTextContent('At an event');
    });

    it('moves on with the Japanese timetable while the bot is off', () => {
        mockData = { mascot: { displayName: 'イベマちゃん', isActive: false }, location };
        render(<MascotStatus />);
        expect(screen.getByRole('button', { name: 'イベマちゃん: At work' })).toBeInTheDocument();

        act(() => {
            jest.advanceTimersByTime(61 * 60 * 1000);
        });
        const button = screen.getByRole('button', { name: 'イベマちゃん: Sleeping' });
        fireEvent.click(button);
        expect(screen.getByRole('dialog')).toHaveTextContent('イベマちゃん: Sleeping');
    });

    it('stops trusting an old "active" answer when refetching keeps failing', () => {
        mockData = { mascot: { displayName: 'イベマちゃん', isActive: true }, location };
        mockUpdatedAt = Date.now();
        render(<MascotStatus />);
        expect(screen.getByRole('button')).toHaveTextContent('On the way');

        act(() => {
            jest.advanceTimersByTime(16 * 60 * 1000);
        });
        expect(screen.getByRole('button')).toHaveTextContent('At work');
    });

    it('shows nothing before the bot has ever run', () => {
        mockData = {};
        const { container } = render(<MascotStatus />);
        expect(container).toBeEmptyDOMElement();
    });
});
