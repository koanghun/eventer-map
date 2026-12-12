import { render, screen, fireEvent } from '@testing-library/react';
import '@testing-library/jest-dom';
import type { ReactNode } from 'react';
import { I18nextProvider } from 'react-i18next';
import i18n from '../../i18n/config';
import SingleEventInfoWindow from './SingleEventInfoWindow';

const mockArtists = Array.from({ length: 10 }, (_, i) => ({
    id: `artist-${i}`,
    officialName: `Artist ${i}`,
}));

jest.mock('../../hooks/useMascotLocation', () => ({ useMascotLocation: () => undefined }));

jest.mock('./LatLngOverlay', () => ({
    __esModule: true,
    default: ({ children }: { children: ReactNode }) => <div>{children}</div>,
}));

jest.mock('../../api/generated/events/events', () => ({
    useGetEventsEventId: () => ({ data: { id: 'event-1', artists: mockArtists } }),
}));

describe('SingleEventInfoWindow', () => {
    beforeAll(async () => {
        await i18n.changeLanguage('en');
    });

    it('collapses a long artist list and toggles it', () => {
        render(
            <I18nextProvider i18n={i18n}>
                <SingleEventInfoWindow
                    event={{ id: 'event-1', title: 'Big Show' } as never}
                    position={{ lat: 35.6, lng: 139.7 }}
                    onClose={jest.fn()}
                />
            </I18nextProvider>
        );

        expect(screen.getByText('Artist 5')).toBeInTheDocument();
        expect(screen.queryByText('Artist 6')).not.toBeInTheDocument();

        const toggle = screen.getByRole('button', { name: '+4 more' });
        expect(toggle).toHaveAttribute('aria-expanded', 'false');
        fireEvent.click(toggle);

        expect(screen.getByText('Artist 9')).toBeInTheDocument();
        fireEvent.click(screen.getByRole('button', { name: 'Show less' }));
        expect(screen.queryByText('Artist 9')).not.toBeInTheDocument();
    });
});
