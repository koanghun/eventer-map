import { fireEvent, render, screen } from '@testing-library/react';
import '@testing-library/jest-dom';
import { I18nextProvider } from 'react-i18next';
import i18n from '../../i18n/config';
import RecapDialog from './RecapDialog';
import type { GetUsersMeRecapParams, UserRecap } from '../../api/generated/model';

jest.mock('../../context/ThemeContext', () => ({
    useTheme: () => ({ theme: 'light' }),
}));

jest.mock('@react-google-maps/api', () => {
    const React = require('react');
    return {
        GoogleMap: ({ children }: { children?: React.ReactNode }) =>
            React.createElement('div', { 'data-testid': 'google-map' }, children),
        MarkerF: () => null,
        PolylineF: () => null,
    };
});

const recap: UserRecap = {
    year: 2026,
    eventCount: 3,
    venueCount: 2,
    regionCount: 2,
    artistCount: 1,
    monthlyEventCounts: [1, 0, 2, 0, 0, 0, 0, 0, 0, 0, 0, 0],
    topVenues: [{ venueId: 'v1', name: 'Nippon Budokan', eventCount: 2 }],
    topRegions: [
        { prefectureCode: 13, eventCount: 2 },
        { prefectureCode: 27, eventCount: 1 },
    ],
    topArtists: [{ artistId: 'a1', name: 'Some Band', eventCount: 3 }],
    timeline: [
        { eventId: 'e1', title: 'New Year Live', startTime: '2026-01-02T10:00:00Z', venueId: 'v1', venueName: 'Nippon Budokan', latitude: 35.69, longitude: 139.75 },
        { eventId: 'e2', title: 'Spring Live', startTime: '2026-03-02T10:00:00Z', venueId: 'v1', venueName: 'Nippon Budokan', latitude: 35.69, longitude: 139.75 },
        { eventId: 'e3', title: 'Online Show', startTime: '2026-03-20T10:00:00Z' },
    ],
};

const mockUseRecap = jest.fn();
jest.mock('../../api/generated/user/user', () => ({
    useGetUsersMeRecap: (params: GetUsersMeRecapParams, options: unknown) => mockUseRecap(params, options),
}));

function renderDialog() {
    return render(
        <I18nextProvider i18n={i18n}>
            <RecapDialog open onOpenChange={jest.fn()} avatarInitial="K" />
        </I18nextProvider>
    );
}

describe('RecapDialog', () => {
    beforeEach(async () => {
        await i18n.changeLanguage('en');
        mockUseRecap.mockReset();
    });

    it('shows stats, ranked lists and the map tour for the selected year', () => {
        mockUseRecap.mockReturnValue({ data: recap, isLoading: false, isError: false });
        renderDialog();

        const year = new Date().getFullYear();
        expect(mockUseRecap).toHaveBeenCalledWith({ year }, { query: { enabled: true } });
        expect(screen.getByText('Some Band')).toBeInTheDocument();
        expect(screen.getByText('Tokyo')).toBeInTheDocument();
        expect(screen.getByText('Osaka')).toBeInTheDocument();
        expect(screen.getByTestId('google-map')).toBeInTheDocument();
        expect(screen.getByText('New Year Live')).toBeInTheDocument();
        expect(screen.getByText('1 / 2')).toBeInTheDocument();
    });

    it('moves between years and shows an empty state', () => {
        mockUseRecap.mockReturnValue({ data: { ...recap, eventCount: 0, timeline: [] }, isLoading: false, isError: false });
        renderDialog();

        const year = new Date().getFullYear();
        expect(screen.getByRole('button', { name: 'Next year' })).toBeDisabled();
        fireEvent.click(screen.getByRole('button', { name: 'Previous year' }));
        expect(mockUseRecap).toHaveBeenLastCalledWith({ year: year - 1 }, { query: { enabled: true } });
        expect(screen.getByText(`${year - 1} Recap`)).toBeInTheDocument();
        expect(screen.getByText(new RegExp(`didn't attend any events in ${year - 1}`))).toBeInTheDocument();
    });
});
