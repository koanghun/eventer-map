import { act, fireEvent, render, screen } from '@testing-library/react';
import ContactLinks from './ContactLinks';
import ProfileImageRightsNotice from './ProfileImageRightsNotice';
import TermsDialog from './TermsDialog';
import { useTermsDialogStore } from '../../store/useTermsDialogStore';

const MAIL_COPY: Record<string, string> = {
    'terms.reportMail.subject': '[신고] A&B',
    'terms.reportMail.body': 'URL:\n권리자:\n',
};

jest.mock('react-router-dom', () => ({
    Link: ({ to, children, ...rest }: { to: string; children: React.ReactNode }) => {
        const React = require('react');
        return React.createElement('a', { href: to, ...rest }, children);
    },
}));

jest.mock('react-i18next', () => ({
    useTranslation: () => ({ t: (key: string) => MAIL_COPY[key] ?? key }),
}));

describe('TermsDialog', () => {
    afterEach(() => {
        act(() => useTermsDialogStore.getState().setOpen(false));
    });

    it('opens from the contact links and renders every terms section', () => {
        render(
            <>
                <ContactLinks />
                <TermsDialog />
            </>
        );
        expect(screen.queryByText('terms.title')).toBeNull();

        fireEvent.click(screen.getByRole('button', { name: 'footer.terms' }));

        screen.getByText('terms.title');
        for (const key of ['about', 'account', 'userContent', 'prohibited', 'removal', 'report', 'disclaimer', 'changes']) {
            screen.getByText(new RegExp(`terms\\.sections\\.${key}\\.title`));
        }
        screen.getByText('terms.sections.prohibited.item5');
        expect(screen.getByRole('link', { name: 'footer.privacy' }).getAttribute('href')).toBe('/privacy');
    });

    it('opens from the profile image rights notice', () => {
        render(
            <>
                <ProfileImageRightsNotice />
                <TermsDialog />
            </>
        );

        fireEvent.click(screen.getByRole('button', { name: 'footer.terms' }));

        screen.getByText('terms.title');
    });

    it('points the infringement report links at a prefilled, encoded email', () => {
        render(
            <>
                <ContactLinks />
                <TermsDialog />
            </>
        );
        act(() => useTermsDialogStore.getState().setOpen(true));

        const expected =
            'mailto:eventermap.official@gmail.com' +
            `?subject=${encodeURIComponent('[신고] A&B')}` +
            `&body=URL%3A%0D%0A${encodeURIComponent('권리자:')}%0D%0A`;
        expect(screen.getByRole('link', { name: 'terms.reportLink' }).getAttribute('href')).toBe(expected);
        expect(screen.getByRole('link', { name: 'footer.reportInfringement', hidden: true }).getAttribute('href')).toBe(expected);
    });
});
