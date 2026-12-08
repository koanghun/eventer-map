import { render, screen } from '@testing-library/react';
import '@testing-library/jest-dom';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { I18nextProvider } from 'react-i18next';
import i18n from '../../i18n/config';
import { CreditVoteSection } from './CreditVoteSection';

jest.mock('../../context/AuthContext', () => ({
    useAuth: () => ({ isAuthenticated: true, user: { id: 'voter' } }),
}));

const idleMutation = () => ({ mutate: jest.fn(), isPending: false });

jest.mock('../../api/generated/events/events', () => ({
    getGetEventsEventIdQueryKey: (id: string) => [`/events/${id}`],
    getGetEventsQueryKey: () => ['/events'],
    usePutEventsEventIdCredit: () => idleMutation(),
}));
jest.mock('../../api/generated/artists/artists', () => ({
    getGetArtistsArtistIdQueryKey: (id: string) => [`/artists/${id}`],
    getGetArtistsQueryKey: () => ['/artists'],
    usePutArtistsArtistIdCredit: () => idleMutation(),
}));
jest.mock('../../api/generated/venues/venues', () => ({
    getGetVenuesVenueIdQueryKey: (id: string) => [`/venues/${id}`],
    usePutVenuesVenueIdCredit: () => idleMutation(),
}));

const renderSection = (status: string) =>
    render(
        <QueryClientProvider client={new QueryClient()}>
            <I18nextProvider i18n={i18n}>
                <CreditVoteSection entityType="EVENT" entityId="e1" status={status} authorId="author" creditScore={3} creditCount={3} />
            </I18nextProvider>
        </QueryClientProvider>
    );

describe('CreditVoteSection', () => {
    it('shows vote buttons while the entity is pending', () => {
        renderSection('PENDING');
        expect(screen.getByRole('button', { name: /\+1/ })).toBeInTheDocument();
        expect(screen.getByRole('button', { name: /-1/ })).toBeInTheDocument();
    });

    it('hides vote buttons once the entity is approved but keeps the score', () => {
        renderSection('APPROVED');
        expect(screen.queryByRole('button')).not.toBeInTheDocument();
        expect(screen.getByText('+3')).toBeInTheDocument();
    });
});
