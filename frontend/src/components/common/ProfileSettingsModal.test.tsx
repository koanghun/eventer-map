import { render, screen } from '@testing-library/react';
import '@testing-library/jest-dom';
import { I18nextProvider } from 'react-i18next';
import i18n from '../../i18n/config';
import ProfileSettingsModal from './ProfileSettingsModal';

const longXUsername = 'super_long_unbroken_x_username_for_overflow_regression_test';

jest.mock('../../context/AuthContext', () => ({
    useAuth: () => ({
        user: {
            id: 'user-1',
            email: 'very.long.email.address.for.testing@subdomain.example.com',
            displayName: 'TestUser',
            hasPassword: true,
            isGoogleLinked: true,
            isXLinked: true,
            xUsername: longXUsername,
        },
        refreshUser: jest.fn(),
        deleteAccount: jest.fn(),
    }),
}));

jest.mock('@react-oauth/google', () => ({
    useGoogleLogin: () => jest.fn(),
}));

jest.mock('../../api/generated/user/user', () => ({
    usePatchUsersMe: () => ({ mutateAsync: jest.fn() }),
    usePutUsersMePassword: () => ({ mutateAsync: jest.fn() }),
    usePostUsersMeLinkGoogle: () => ({ mutateAsync: jest.fn() }),
    usePostUsersMeUnlinkGoogle: () => ({ mutateAsync: jest.fn() }),
    usePostUsersMeLinkXAuthorize: () => ({ mutateAsync: jest.fn() }),
    usePostUsersMeLinkX: () => ({ mutateAsync: jest.fn() }),
    usePostUsersMeUnlinkX: () => ({ mutateAsync: jest.fn() }),
    usePostUsersMeReauthXAuthorize: () => ({ mutateAsync: jest.fn() }),
    usePostUsersMeReauthX: () => ({ mutateAsync: jest.fn() }),
}));

describe('ProfileSettingsModal & DialogContent layout overflow regression', () => {
    beforeEach(async () => {
        await i18n.changeLanguage('ko');
    });

    it('uses grid-cols-1 on DialogContent and truncates long linked X usernames while keeping buttons shrink-0', () => {
        render(
            <I18nextProvider i18n={i18n}>
                <ProfileSettingsModal isOpen={true} onClose={jest.fn()} />
            </I18nextProvider>
        );

        const dialog = screen.getByRole('dialog');
        expect(dialog).toHaveClass('grid-cols-1');

        const nicknameInput = screen.getByLabelText(/Nickname|닉네임/i);
        expect(nicknameInput).toHaveClass('min-w-0', 'flex-1');

        const saveButton = screen.getByRole('button', { name: i18n.t('common.save', '저장') });
        expect(saveButton).toHaveClass('shrink-0');

        const xStatusSpan = screen.getByTitle(`@${longXUsername}`);
        expect(xStatusSpan).toHaveClass('truncate');

        const disconnectButtons = screen.getAllByRole('button', {
            name: i18n.t('profile.disconnect', '해제'),
        });
        expect(disconnectButtons.length).toBe(2);
        disconnectButtons.forEach((btn) => {
            expect(btn).toHaveClass('shrink-0');
        });
    });
});
