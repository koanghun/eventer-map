import { render, screen } from '@testing-library/react';
import LegalPage from './LegalPage';

jest.mock('react-router-dom', () => ({
    Link: ({ to, children, ...rest }: { to: string; children: React.ReactNode }) => {
        const React = require('react');
        return React.createElement('a', { href: to, ...rest }, children);
    },
}));

jest.mock('react-i18next', () => ({
    useTranslation: () => ({ t: (key: string) => key }),
}));

describe('LegalPage', () => {
    it('renders every privacy section, including the Google Calendar Limited Use disclosure', () => {
        render(<LegalPage doc="privacy" />);

        screen.getByRole('heading', { name: 'privacy.title' });
        for (const key of ['about', 'collected', 'purpose', 'googleCalendar', 'browserStorage', 'thirdParties', 'retention', 'rights', 'security', 'changes']) {
            screen.getByText(new RegExp(`privacy\\.sections\\.${key}\\.title`));
        }
        screen.getByText('privacy.sections.googleCalendar.item6');
        screen.getByText('privacy.sections.collected.item6');
        expect(screen.getByRole('link', { name: 'privacy.googlePolicyLink' }).getAttribute('href')).toBe(
            'https://developers.google.com/terms/api-services-user-data-policy'
        );
        expect(screen.getByRole('link', { name: 'footer.terms' }).getAttribute('href')).toBe('/terms');
    });

    it('renders the terms as a standalone page that links to the privacy policy', () => {
        render(<LegalPage doc="terms" />);

        screen.getByRole('heading', { name: 'terms.title' });
        screen.getByText('terms.sections.changes.item1');
        expect(screen.getByRole('link', { name: 'footer.privacy' }).getAttribute('href')).toBe('/privacy');
        expect(screen.getByRole('link', { name: 'legal.backToMap' }).getAttribute('href')).toBe('/');
    });
});
