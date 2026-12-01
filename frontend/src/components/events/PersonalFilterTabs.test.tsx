import { fireEvent, render, screen } from '@testing-library/react';
import '@testing-library/jest-dom';
import { I18nextProvider } from 'react-i18next';
import i18n from '../../i18n/config';
import PersonalFilterTabs from './PersonalFilterTabs';

const mockNavigate = jest.fn();
let mockSearch = '';

jest.mock('react-router-dom', () => ({
    useNavigate: () => mockNavigate,
    useLocation: () => ({ pathname: '/', search: mockSearch }),
    useSearchParams: () => [new URLSearchParams(mockSearch)],
}));

const renderTabs = (search: string) => {
    mockSearch = search;
    render(
        <I18nextProvider i18n={i18n}>
            <PersonalFilterTabs />
        </I18nextProvider>
    );
    return screen.getAllByRole('button');
};

describe('PersonalFilterTabs', () => {
    beforeEach(() => mockNavigate.mockClear());

    it('marks only the active filter as pressed (followingArtists wins over myAction)', () => {
        const [bookmarked, attending, following] = renderTabs('?myAction=bookmarked&followingArtists=true');
        expect(bookmarked).toHaveAttribute('aria-pressed', 'false');
        expect(attending).toHaveAttribute('aria-pressed', 'false');
        expect(following).toHaveAttribute('aria-pressed', 'true');
    });

    it('switches from one filter to another, dropping the previous one', () => {
        const [, attending] = renderTabs('?followingArtists=true&start=2026-12-01&venueId=v1');
        fireEvent.click(attending);
        expect(mockNavigate).toHaveBeenCalledWith('/?myAction=attending', { replace: true });
    });

    it('clears the filter when the active tab is clicked again', () => {
        const [bookmarked] = renderTabs('?myAction=bookmarked&start=2026-01-01');
        fireEvent.click(bookmarked);
        expect(mockNavigate).toHaveBeenCalledWith('/', { replace: true });
    });
});
