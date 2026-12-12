import { render, screen } from '@testing-library/react';
import '@testing-library/jest-dom';
import { I18nextProvider } from 'react-i18next';
import i18n from '../../i18n/config';
import EventList from './EventList';

jest.mock('../../hooks/useMascotLocation', () => ({ useMascotLocation: () => undefined }));

jest.mock('../../context/AuthContext', () => ({
    useAuth: () => ({
        user: { id: 'admin-1', role: 'ADMIN' },
    }),
}));

describe('EventList layout overflow regression', () => {
    beforeEach(async () => {
        await i18n.changeLanguage('ko');
    });

    it('wraps long unbroken event titles with min-w-0 and flex-1 without pushing action buttons out', () => {
        const longUnbrokenTitle = 'SuperLongUnbrokenEventTitleWithoutSpaces1234567890'.repeat(2);
        const longVenueName = 'SuperLongUnbrokenVenueNameWithoutSpaces1234567890';

        render(
            <I18nextProvider i18n={i18n}>
                <EventList
                    events={[
                        {
                            id: 'evt-overflow',
                            title: longUnbrokenTitle,
                            venueName: longVenueName,
                            status: 'APPROVED',
                            attendeeCount: 42,
                        },
                    ]}
                    loading={false}
                    onEventEdit={jest.fn()}
                    onEventDelete={jest.fn()}
                />
            </I18nextProvider>
        );

        const titleHeading = screen.getByRole('heading', { level: 4, name: longUnbrokenTitle });
        expect(titleHeading).toHaveClass('min-w-0', 'flex-1', 'break-words');

        const venueText = screen.getByText(longVenueName);
        expect(venueText).toHaveClass('truncate');

        expect(screen.getByTitle(i18n.t('buttons.edit'))).toBeInTheDocument();
        expect(screen.getByTitle(i18n.t('buttons.delete'))).toBeInTheDocument();
    });
});
