import { cleanup, render, screen, fireEvent, waitFor } from '@testing-library/react';
import '@testing-library/jest-dom';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { I18nextProvider } from 'react-i18next';
import i18n from '../../i18n/config';
import { ArtistInfoCard, FollowingArtistsInfoCard } from './EntityInfoCard';

let mockAuthState: {
    isAuthenticated: boolean;
    user: { id: string; role: 'USER' | 'ADMIN' } | null;
} = {
    isAuthenticated: true,
    user: { id: 'user-1', role: 'USER' },
};

jest.mock('../../context/AuthContext', () => ({
    useAuth: () => mockAuthState,
}));

const mockFollowingArtists = [
    { id: 'artist-1', officialName: 'YOASOBI', rating: 4.8 },
    { id: 'artist-2', officialName: 'Perfume', rating: 4.9 },
];

jest.mock('../../api/generated/user/user', () => ({
    ...jest.requireActual('../../api/generated/user/user'),
    getGetUsersMeFollowingArtistsQueryKey: () => ['/users/me/following-artists'],
    getGetUsersMeFollowingArtistsEventsQueryKey: () => ['/users/me/following-artists/events'],
    useGetUsersMeFollowingArtists: () => ({
        data: mockFollowingArtists,
        isLoading: false,
        isError: false,
        refetch: jest.fn(),
    }),
}));

const mockUnfollowMutate = jest.fn();
const mockUpdateArtistMutateAsync = jest.fn();

jest.mock('../../api/generated/artists/artists', () => ({
    ...jest.requireActual('../../api/generated/artists/artists'),
    getGetArtistsArtistIdQueryKey: (id: string) => [`/artists/${id}`],
    getGetArtistsQueryKey: () => ['/artists'],
    getGetArtistsArtistIdFollowersQueryKey: (id: string) => [`/artists/${id}/followers`],
    useGetArtistsArtistIdFollowers: () => ({ data: [] }),
    usePostArtistsArtistIdFollow: () => ({ isPending: false, mutate: jest.fn() }),
    useDeleteArtistsArtistIdFollow: () => ({ isPending: false, mutate: mockUnfollowMutate }),
    usePutArtistsArtistId: () => ({ isPending: false, mutateAsync: mockUpdateArtistMutateAsync }),
    usePutArtistsArtistIdCredit: () => ({ isPending: false, mutate: jest.fn() }),
}));

jest.mock('../../api/generated/events/events', () => ({
    ...jest.requireActual('../../api/generated/events/events'),
    getGetEventsQueryKey: () => ['/events'],
    usePutEventsEventIdCredit: () => ({ isPending: false, mutate: jest.fn() }),
}));

jest.mock('../../api/generated/modification-requests/modification-requests', () => ({
    ...jest.requireActual('../../api/generated/modification-requests/modification-requests'),
    useListModificationRequests: () => ({ data: { requests: [] }, isLoading: false }),
}));

describe('EntityInfoCard collapse behavior for single vs multiple artists', () => {
    const originalCreateObjectURL = URL.createObjectURL;
    const originalRevokeObjectURL = URL.revokeObjectURL;

    beforeEach(async () => {
        jest.clearAllMocks();
        mockAuthState = { isAuthenticated: true, user: { id: 'user-1', role: 'USER' } };
        mockUpdateArtistMutateAsync.mockResolvedValue({ id: 'artist-1', officialName: 'YOASOBI' });
        URL.createObjectURL = jest.fn().mockReturnValue('blob:artist-edit-preview');
        URL.revokeObjectURL = jest.fn();
        await i18n.changeLanguage('ko');
    });

    afterEach(() => {
        cleanup();
        URL.createObjectURL = originalCreateObjectURL;
        URL.revokeObjectURL = originalRevokeObjectURL;
    });

    const renderWithProviders = (ui: React.ReactElement) => {
        const queryClient = new QueryClient();
        return render(
            <QueryClientProvider client={queryClient}>
                <I18nextProvider i18n={i18n}>{ui}</I18nextProvider>
            </QueryClientProvider>
        );
    };

    it('renders FollowingArtistsInfoCard collapsed/hidden by default and expands on click', () => {
        const onSelectArtist = jest.fn();
        renderWithProviders(
            <FollowingArtistsInfoCard resetKey="following" onSelectArtist={onSelectArtist} />
        );

        const toggleBtn = screen.getByRole('button', { name: /출연자 정보/ });
        expect(toggleBtn).toHaveAttribute('aria-expanded', 'false');
        expect(screen.queryByText('YOASOBI')).not.toBeInTheDocument();
        expect(screen.queryByText('Perfume')).not.toBeInTheDocument();

        fireEvent.click(toggleBtn);

        expect(toggleBtn).toHaveAttribute('aria-expanded', 'true');
        expect(screen.getByText('YOASOBI')).toBeInTheDocument();
        expect(screen.getByText('Perfume')).toBeInTheDocument();

        fireEvent.click(screen.getByText('YOASOBI'));
        expect(onSelectArtist).toHaveBeenCalledWith({ id: 'artist-1', name: 'YOASOBI' });
    });

    it('renders single ArtistInfoCard expanded by default', () => {
        renderWithProviders(
            <ArtistInfoCard
                artistId="artist-1"
                artist={{ id: 'artist-1', officialName: 'YOASOBI', status: 'APPROVED' } as any}
                isLoading={false}
                isError={false}
            />
        );

        const toggleBtn = screen.getByRole('button', { name: /출연자 정보/ });
        expect(toggleBtn).toHaveAttribute('aria-expanded', 'true');
        expect(screen.getByText('YOASOBI')).toBeInTheDocument();

        fireEvent.click(toggleBtn);
        expect(toggleBtn).toHaveAttribute('aria-expanded', 'false');
        expect(screen.queryByText('YOASOBI')).not.toBeInTheDocument();
    });

    it('resets ArtistInfoCard collapse and image error state immediately when artist props change', () => {
        const { rerender } = renderWithProviders(
            <ArtistInfoCard
                artistId="artist-1"
                artist={{
                    id: 'artist-1',
                    officialName: 'YOASOBI',
                    profileImageUrl: 'https://example.com/broken.jpg',
                    status: 'APPROVED',
                } as any}
                isLoading={false}
                isError={false}
            />
        );

        const img = screen.getByRole('img', { name: 'YOASOBI' });
        fireEvent.error(img);
        expect(screen.queryByRole('img', { name: 'YOASOBI' })).not.toBeInTheDocument();

        const toggleBtn = screen.getByRole('button', { name: /출연자 정보/ });
        fireEvent.click(toggleBtn);
        expect(toggleBtn).toHaveAttribute('aria-expanded', 'false');

        const queryClient = new QueryClient();
        rerender(
            <QueryClientProvider client={queryClient}>
                <I18nextProvider i18n={i18n}>
                    <ArtistInfoCard
                        artistId="artist-2"
                        artist={{
                            id: 'artist-2',
                            officialName: 'Perfume',
                            profileImageUrl: 'https://example.com/perfume.jpg',
                            status: 'APPROVED',
                        } as any}
                        isLoading={false}
                        isError={false}
                    />
                </I18nextProvider>
            </QueryClientProvider>
        );

        expect(screen.getByRole('button', { name: /출연자 정보/ })).toHaveAttribute('aria-expanded', 'true');
        expect(screen.getByRole('img', { name: 'Perfume' })).toHaveAttribute(
            'src',
            'https://example.com/perfume.jpg'
        );

        // Returning to artist-1 (A -> B -> A) must NOT resurrect stale collapsed/imgError state
        rerender(
            <QueryClientProvider client={queryClient}>
                <I18nextProvider i18n={i18n}>
                    <ArtistInfoCard
                        artistId="artist-1"
                        artist={{
                            id: 'artist-1',
                            officialName: 'YOASOBI',
                            profileImageUrl: 'https://example.com/broken.jpg',
                            status: 'APPROVED',
                        } as any}
                        isLoading={false}
                        isError={false}
                    />
                </I18nextProvider>
            </QueryClientProvider>
        );

        expect(screen.getByRole('button', { name: /출연자 정보/ })).toHaveAttribute('aria-expanded', 'true');
        expect(screen.getByRole('img', { name: 'YOASOBI' })).toHaveAttribute(
            'src',
            'https://example.com/broken.jpg'
        );
    });

    it('resets FollowingArtistsInfoCard collapse state when resetKey changes and cycles A -> B -> A', () => {
        const { rerender } = renderWithProviders(
            <FollowingArtistsInfoCard resetKey="following-1" />
        );

        const toggleBtn = screen.getByRole('button', { name: /출연자 정보/ });
        expect(toggleBtn).toHaveAttribute('aria-expanded', 'false');

        fireEvent.click(toggleBtn);
        expect(toggleBtn).toHaveAttribute('aria-expanded', 'true');

        const queryClient = new QueryClient();
        rerender(
            <QueryClientProvider client={queryClient}>
                <I18nextProvider i18n={i18n}>
                    <FollowingArtistsInfoCard resetKey="following-2" />
                </I18nextProvider>
            </QueryClientProvider>
        );

        expect(screen.getByRole('button', { name: /출연자 정보/ })).toHaveAttribute('aria-expanded', 'false');

        // Returning to following-1 must stay collapsed (no ghost resurrection)
        rerender(
            <QueryClientProvider client={queryClient}>
                <I18nextProvider i18n={i18n}>
                    <FollowingArtistsInfoCard resetKey="following-1" />
                </I18nextProvider>
            </QueryClientProvider>
        );

        expect(screen.getByRole('button', { name: /출연자 정보/ })).toHaveAttribute('aria-expanded', 'false');
    });

    it('allows ADMIN to edit an APPROVED artist including uploading a new profile image', async () => {
        mockAuthState = { isAuthenticated: true, user: { id: 'admin-1', role: 'ADMIN' } };

        renderWithProviders(
            <ArtistInfoCard
                artistId="artist-1"
                artist={{
                    id: 'artist-1',
                    officialName: 'YOASOBI',
                    hiragana: 'よあそび',
                    disambiguation: '유닛',
                    gender: 'FEMALE',
                    profileImageUrl: 'https://example.com/old.png',
                    status: 'APPROVED',
                } as any}
                isLoading={false}
                isError={false}
            />
        );

        fireEvent.click(screen.getByRole('button', { name: '수정' }));
        expect(screen.getByText('출연자 정보 수정')).toBeInTheDocument();

        const fileInput = screen.getByLabelText(/프로필 이미지/) as HTMLInputElement;
        const pngFile = new File(['png-content'], 'new-avatar.png', { type: 'image/png' });
        fireEvent.change(fileInput, { target: { files: [pngFile] } });

        expect(screen.getByTitle('new-avatar.png')).toBeInTheDocument();

        fireEvent.change(screen.getByLabelText(/공식 이름/), { target: { value: 'YOASOBI Official' } });
        fireEvent.click(screen.getByRole('button', { name: '저장' }));

        await waitFor(() => {
            expect(mockUpdateArtistMutateAsync).toHaveBeenCalledWith({
                artistId: 'artist-1',
                data: {
                    officialName: 'YOASOBI Official',
                    gender: 'FEMALE',
                    hiragana: 'よあそび',
                    disambiguation: '유닛',
                    profileImage: pngFile,
                },
            });
        });
    });

    it('keeps the MIXED gender when saving the artist edit form', async () => {
        mockAuthState = { isAuthenticated: true, user: { id: 'admin-1', role: 'ADMIN' } };

        renderWithProviders(
            <ArtistInfoCard
                artistId="artist-1"
                artist={{ id: 'artist-1', officialName: 'YOASOBI', gender: 'MIXED', status: 'APPROVED' }}
                isLoading={false}
                isError={false}
            />
        );

        fireEvent.click(screen.getByRole('button', { name: '수정' }));
        expect(screen.getByRole('button', { name: '혼성' })).toBeInTheDocument();
        fireEvent.click(screen.getByRole('button', { name: '저장' }));

        await waitFor(() => {
            expect(mockUpdateArtistMutateAsync).toHaveBeenCalledWith({
                artistId: 'artist-1',
                data: expect.objectContaining({ gender: 'MIXED' }),
            });
        });
    });

    it('saves the UNKNOWN gender selected in the artist edit form', async () => {
        mockAuthState = { isAuthenticated: true, user: { id: 'admin-1', role: 'ADMIN' } };

        renderWithProviders(
            <ArtistInfoCard
                artistId="artist-1"
                artist={{ id: 'artist-1', officialName: 'YOASOBI', gender: 'FEMALE', status: 'APPROVED' }}
                isLoading={false}
                isError={false}
            />
        );

        fireEvent.click(screen.getByRole('button', { name: '수정' }));
        fireEvent.click(screen.getByRole('button', { name: '알 수 없음' }));
        fireEvent.click(screen.getByRole('button', { name: '저장' }));

        await waitFor(() => {
            expect(mockUpdateArtistMutateAsync).toHaveBeenCalledWith({
                artistId: 'artist-1',
                data: expect.objectContaining({ gender: 'UNKNOWN' }),
            });
        });
    });

    it('opens ADMIN direct edit form with profile image upload when clicking propose edit in ModificationRequestsSection', () => {
        mockAuthState = { isAuthenticated: true, user: { id: 'admin-1', role: 'ADMIN' } };

        renderWithProviders(
            <ArtistInfoCard
                artistId="artist-1"
                artist={{
                    id: 'artist-1',
                    officialName: 'YOASOBI',
                    gender: 'FEMALE',
                    status: 'APPROVED',
                } as any}
                isLoading={false}
                isError={false}
            />
        );

        fireEvent.click(screen.getByRole('button', { name: /공인 데이터 수정 요청/ }));
        fireEvent.click(screen.getByRole('button', { name: '수정 요청' }));

        expect(screen.getByText('출연자 정보 수정')).toBeInTheDocument();
        expect(screen.getByLabelText(/프로필 이미지/)).toBeInTheDocument();
    });

        it('allows non-admin author to edit PENDING artist text fields and profile image', async () => {
            mockAuthState = { isAuthenticated: true, user: { id: 'author-1', role: 'USER' } };

            renderWithProviders(
                <ArtistInfoCard
                    artistId="artist-pending"
                    artist={{
                        id: 'artist-pending',
                        officialName: 'Pending Singer',
                        gender: 'MALE',
                        status: 'PENDING',
                        authorId: 'author-1',
                    } as any}
                    isLoading={false}
                    isError={false}
                />
            );

            fireEvent.click(screen.getByRole('button', { name: '수정' }));
            expect(screen.getByText('출연자 정보 수정')).toBeInTheDocument();

            const fileInput = screen.getByLabelText(/프로필 이미지/) as HTMLInputElement;
            const pngFile = new File(['png-content'], 'pending-avatar.png', { type: 'image/png' });
            fireEvent.change(fileInput, { target: { files: [pngFile] } });

            fireEvent.change(screen.getByLabelText(/공식 이름/), { target: { value: 'Pending Singer Edited' } });
            fireEvent.click(screen.getByRole('button', { name: '저장' }));

            await waitFor(() => {
                expect(mockUpdateArtistMutateAsync).toHaveBeenCalledWith({
                    artistId: 'artist-pending',
                    data: {
                        officialName: 'Pending Singer Edited',
                        gender: 'MALE',
                        hiragana: '',
                        disambiguation: '',
                        profileImage: pngFile,
                    },
                });
            });
        });

        it('does not show direct edit button to non-admin users viewing an APPROVED artist', () => {
            mockAuthState = { isAuthenticated: true, user: { id: 'user-1', role: 'USER' } };

            renderWithProviders(
                <ArtistInfoCard
                    artistId="artist-1"
                    artist={{
                        id: 'artist-1',
                        officialName: 'YOASOBI',
                        gender: 'FEMALE',
                        status: 'APPROVED',
                        authorId: 'user-1',
                    } as any}
                    isLoading={false}
                    isError={false}
                />
            );

            expect(screen.queryByRole('button', { name: '수정' })).not.toBeInTheDocument();
        });

        it('rejects unsupported file type or oversized image in ADMIN artist edit form', () => {
            mockAuthState = { isAuthenticated: true, user: { id: 'admin-1', role: 'ADMIN' } };

            renderWithProviders(
                <ArtistInfoCard
                    artistId="artist-1"
                    artist={{
                        id: 'artist-1',
                        officialName: 'YOASOBI',
                        gender: 'FEMALE',
                        status: 'APPROVED',
                    } as any}
                    isLoading={false}
                    isError={false}
                />
            );

            fireEvent.click(screen.getByRole('button', { name: '수정' }));
            const fileInput = screen.getByLabelText(/프로필 이미지/) as HTMLInputElement;

            const gifFile = new File(['gif'], 'avatar.gif', { type: 'image/gif' });
            fireEvent.change(fileInput, { target: { files: [gifFile] } });
            expect(screen.queryByTitle('avatar.gif')).not.toBeInTheDocument();

            const oversizedPng = new File(['x'], 'huge.png', { type: 'image/png' });
            Object.defineProperty(oversizedPng, 'size', { value: 5 * 1024 * 1024 + 1 });
            fireEvent.change(fileInput, { target: { files: [oversizedPng] } });
            expect(screen.queryByTitle('huge.png')).not.toBeInTheDocument();
        });
    });

