import { act, fireEvent, render, screen } from '@testing-library/react';
import '@testing-library/jest-dom';
import type { ReactNode } from 'react';
import i18n from '../../i18n/config';
import type { MascotLocation } from '../../api/generated/model';
import MascotMarker from './MascotMarker';
import MascotEventBadge from '../common/MascotEventBadge';

let mockLocation: MascotLocation | undefined;

jest.mock('../../hooks/useMascotLocation', () => ({ useMascotLocation: () => mockLocation }));
jest.mock('../../hooks/useMovingOverlay', () => ({
    useMovingOverlay: (lat: number, lng: number) => ({ initialPosition: { lat, lng }, onLoad: () => undefined }),
}));
jest.mock('@react-google-maps/api', () => ({
    OverlayViewF: ({ position, children }: { position: { lat: number }; children: ReactNode }) => (
        <div data-testid="overlay" data-lat={position.lat}>{children}</div>
    ),
}));

const NOW = Date.parse('2026-12-12T01:00:00Z');

const trip = (overrides: Partial<MascotLocation> = {}): MascotLocation => ({
    from: { latitude: 35, longitude: 139 },
    to: { latitude: 37, longitude: 141 },
    departedAt: '2026-12-12T00:00:00Z',
    arrivesAt: '2026-12-12T02:00:00Z',
    displayName: 'イベマちゃん',
    event: { id: 'evt-1', title: 'Big Show' },
    ...overrides,
});

describe('mascot on the map', () => {
    beforeAll(async () => {
        await i18n.changeLanguage('en');
    });
    beforeEach(() => {
        jest.useFakeTimers().setSystemTime(NOW);
        mockLocation = trip();
    });
    afterEach(() => {
        jest.useRealTimers();
    });

    it('walks toward the event and is shown there after arriving', () => {
        render(
            <>
                <MascotMarker onSelectEvent={jest.fn()} />
                <MascotEventBadge eventId="evt-1" />
                <MascotEventBadge eventId="evt-2" />
            </>
        );
        expect(screen.getByTestId('overlay')).toHaveAttribute('data-lat', '36');
        expect(screen.getByRole('button', { name: 'イベマちゃん is on the way to "Big Show"' })).toBeInTheDocument();
        expect(screen.getAllByText(/イベマちゃん is on the way$/)).toHaveLength(1);

        act(() => {
            jest.advanceTimersByTime(61 * 60 * 1000);
        });
        expect(screen.getByTestId('overlay')).toHaveAttribute('data-lat', '37');
        expect(screen.getByRole('button', { name: 'イベマちゃん is near "Big Show"' })).toBeInTheDocument();
        expect(screen.getAllByText('イベマちゃん is here')).toHaveLength(1);
    });

    it('opens the event when clicked', () => {
        const onSelectEvent = jest.fn();
        render(<MascotMarker onSelectEvent={onSelectEvent} />);
        fireEvent.click(screen.getByRole('button'));
        expect(onSelectEvent).toHaveBeenCalledWith({ id: 'evt-1', title: 'Big Show', latitude: 37, longitude: 141 });
    });

    it('cannot be clicked once the event is over', () => {
        mockLocation = trip({ event: undefined });
        render(<MascotMarker onSelectEvent={jest.fn()} />);
        expect(screen.getByRole('button', { name: 'イベマちゃん' })).toBeDisabled();
    });

    it('shows nothing without a location', () => {
        mockLocation = undefined;
        const { container } = render(<MascotMarker onSelectEvent={jest.fn()} />);
        expect(container).toBeEmptyDOMElement();
    });
});
