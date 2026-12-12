import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import '@testing-library/jest-dom';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { I18nextProvider } from 'react-i18next';
import i18n from '../../i18n/config';
import ProfileSettingsModal from './ProfileSettingsModal';

const longXUsername = 'super_long_unbroken_x_username_for_overflow_regression_test';
const mockUploadProfileImage = jest.fn();
const mockRefreshUser = jest.fn();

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
        refreshUser: mockRefreshUser,
        deleteAccount: jest.fn(),
    }),
}));

jest.mock('@react-oauth/google', () => ({
    useGoogleLogin: () => jest.fn(),
}));

jest.mock('../../api/generated/user/user', () => ({
    usePatchUsersMe: () => ({ mutateAsync: jest.fn() }),
    usePutUsersMePassword: () => ({ mutateAsync: jest.fn() }),
    usePutUsersMeProfileImage: () => ({ mutateAsync: mockUploadProfileImage, isPending: false }),
    useDeleteUsersMeProfileImage: () => ({ mutateAsync: jest.fn(), isPending: false }),
    getListMyNotificationsQueryKey: () => ['/users/me/notifications'],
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
            <QueryClientProvider client={new QueryClient()}>
                <I18nextProvider i18n={i18n}>
                    <ProfileSettingsModal isOpen={true} onClose={jest.fn()} />
                </I18nextProvider>
            </QueryClientProvider>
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

describe('ProfileSettingsModal profile photo', () => {
    beforeEach(async () => {
        mockUploadProfileImage.mockReset().mockResolvedValue({});
        mockRefreshUser.mockReset().mockResolvedValue(undefined);
        await i18n.changeLanguage('en');
    });

    const renderModal = (queryClient = new QueryClient()) =>
        render(
            <QueryClientProvider client={queryClient}>
                <I18nextProvider i18n={i18n}>
                    <ProfileSettingsModal isOpen={true} onClose={jest.fn()} />
                </I18nextProvider>
            </QueryClientProvider>
        );

    it('uploads a selected PNG, refreshes the user and refetches lists showing avatars', async () => {
        const queryClient = new QueryClient();
        const threadsKey = ['/events/e1/threads', { limit: 20 }];
        const repliesKey = ['/event-threads/t1/replies'];
        const unrelatedKey = ['/events/e1'];
        [threadsKey, repliesKey, unrelatedKey].forEach((key) => queryClient.setQueryData(key, {}));
        renderModal(queryClient);
        const file = new File(['png'], 'me.png', { type: 'image/png' });
        fireEvent.change(screen.getByTestId('profile-image-input'), { target: { files: [file] } });

        await waitFor(() => expect(mockRefreshUser).toHaveBeenCalled());
        expect(mockUploadProfileImage).toHaveBeenCalledWith({ data: { profileImage: file } });
        expect(queryClient.getQueryState(threadsKey)?.isInvalidated).toBe(true);
        expect(queryClient.getQueryState(repliesKey)?.isInvalidated).toBe(true);
        expect(queryClient.getQueryState(unrelatedKey)?.isInvalidated).toBe(false);
    });

    it('rejects unsupported types and oversized files before uploading', () => {
        renderModal();
        const input = screen.getByTestId('profile-image-input');
        fireEvent.change(input, { target: { files: [new File(['gif'], 'a.gif', { type: 'image/gif' })] } });
        const big = new File(['x'], 'big.jpg', { type: 'image/jpeg' });
        Object.defineProperty(big, 'size', { value: 5 * 1024 * 1024 + 1 });
        fireEvent.change(input, { target: { files: [big] } });

        expect(mockUploadProfileImage).not.toHaveBeenCalled();
    });
});
