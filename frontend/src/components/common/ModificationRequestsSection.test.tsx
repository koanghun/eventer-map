import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import '@testing-library/jest-dom';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { I18nextProvider } from 'react-i18next';
import i18n from '../../i18n/config';
import { ModificationRequestsSection } from './ModificationRequestsSection';

jest.mock('../../context/AuthContext', () => ({
    useAuth: () => ({
        isAuthenticated: true,
        user: { id: 'user-1', role: 'USER' },
    }),
}));

const mockCreateMutateAsync = jest.fn();
const mockCreateImageMutateAsync = jest.fn();
let mockListRequests: any[] = [];

jest.mock('../../api/generated/modification-requests/modification-requests', () => ({
    ...jest.requireActual('../../api/generated/modification-requests/modification-requests'),
    useListModificationRequests: () => ({
        data: { requests: mockListRequests },
        isLoading: false,
    }),
    useCreateModificationRequest: () => ({
        isPending: false,
        mutateAsync: mockCreateMutateAsync,
    }),
    useCreateArtistProfileImageModificationRequest: () => ({
        isPending: false,
        mutateAsync: mockCreateImageMutateAsync,
    }),
    useVoteModificationRequestTrust: () => ({ isPending: false, mutate: jest.fn() }),
    useDeleteModificationRequest: () => ({ isPending: false, mutate: jest.fn() }),
    useApplyModificationRequest: () => ({ isPending: false, mutate: jest.fn() }),
}));

describe('ModificationRequestsSection', () => {
    const originalCreateObjectURL = URL.createObjectURL;
    const originalRevokeObjectURL = URL.revokeObjectURL;

    beforeEach(async () => {
        jest.clearAllMocks();
        mockListRequests = [];
        mockCreateMutateAsync.mockResolvedValue({ status: 'PENDING' });
        mockCreateImageMutateAsync.mockResolvedValue({ status: 'PENDING' });
        URL.createObjectURL = jest.fn().mockReturnValue('blob:mod-request-preview');
        URL.revokeObjectURL = jest.fn();
        await i18n.changeLanguage('ko');
    });

    afterEach(() => {
        cleanup();
        URL.createObjectURL = originalCreateObjectURL;
        URL.revokeObjectURL = originalRevokeObjectURL;
    });

    const renderSection = (props: React.ComponentProps<typeof ModificationRequestsSection>) => {
        const queryClient = new QueryClient({
            defaultOptions: { queries: { retry: false } },
        });
        const utils = render(
            <QueryClientProvider client={queryClient}>
                <I18nextProvider i18n={i18n}>
                    <ModificationRequestsSection {...props} />
                </I18nextProvider>
            </QueryClientProvider>
        );
        return { queryClient, ...utils };
    };

    it('resets accordion and form state when entityId changes', () => {
        const { rerender, queryClient } = renderSection({
            entityType: 'ARTIST',
            entityId: 'artist-1',
            initialValues: { officialName: 'YOASOBI' },
        });

        const toggleBtn = screen.getByRole('button', { name: /공인 데이터 수정 요청/ });
        expect(toggleBtn).toHaveAttribute('aria-expanded', 'false');

        fireEvent.click(toggleBtn);
        expect(toggleBtn).toHaveAttribute('aria-expanded', 'true');

        fireEvent.click(screen.getByRole('button', { name: '수정 요청' }));
        expect(screen.getByDisplayValue('YOASOBI')).toBeInTheDocument();

        rerender(
            <QueryClientProvider client={queryClient}>
                <I18nextProvider i18n={i18n}>
                    <ModificationRequestsSection
                        entityType="ARTIST"
                        entityId="artist-2"
                        initialValues={{ officialName: 'Perfume' }}
                    />
                </I18nextProvider>
            </QueryClientProvider>
        );

        const nextToggle = screen.getByRole('button', { name: /공인 데이터 수정 요청/ });
        expect(nextToggle).toHaveAttribute('aria-expanded', 'false');
        expect(screen.queryByDisplayValue('YOASOBI')).not.toBeInTheDocument();
        expect(screen.queryByDisplayValue('Perfume')).not.toBeInTheDocument();
    });

    it('does not collapse an open accordion or wipe user input when initialValues updates in background', () => {
        const { rerender, queryClient } = renderSection({
            entityType: 'ARTIST',
            entityId: 'artist-1',
            initialValues: { officialName: 'YOASOBI', hiragana: 'よあそび' },
        });

        fireEvent.click(screen.getByRole('button', { name: /공인 데이터 수정 요청/ }));
        fireEvent.click(screen.getByRole('button', { name: '수정 요청' }));

        const nameInput = screen.getByDisplayValue('YOASOBI');
        fireEvent.change(nameInput, { target: { value: 'YOASOBI Official' } });
        expect(screen.getByDisplayValue('YOASOBI Official')).toBeInTheDocument();

        // Simulate background query refetch updating initialValues for the same entity
        rerender(
            <QueryClientProvider client={queryClient}>
                <I18nextProvider i18n={i18n}>
                    <ModificationRequestsSection
                        entityType="ARTIST"
                        entityId="artist-1"
                        initialValues={{ officialName: 'YOASOBI (Updated)', hiragana: 'よあそび' }}
                    />
                </I18nextProvider>
            </QueryClientProvider>
        );

        expect(screen.getByRole('button', { name: /공인 데이터 수정 요청/ })).toHaveAttribute('aria-expanded', 'true');
        expect(screen.getByDisplayValue('YOASOBI Official')).toBeInTheDocument();
    });

    it('initializes proposal form from the latest initialValues when opened', () => {
        const { rerender, queryClient } = renderSection({
            entityType: 'VENUE',
            entityId: 'venue-1',
            initialValues: { officialName: 'Old Hall', address: 'Tokyo', capacity: 1000 },
        });

        fireEvent.click(screen.getByRole('button', { name: /공인 데이터 수정 요청/ }));

        // Update initialValues while accordion is open and form is still closed
        rerender(
            <QueryClientProvider client={queryClient}>
                <I18nextProvider i18n={i18n}>
                    <ModificationRequestsSection
                        entityType="VENUE"
                        entityId="venue-1"
                        initialValues={{ officialName: 'Budokan', address: 'Chiyoda', capacity: 14000 }}
                    />
                </I18nextProvider>
            </QueryClientProvider>
        );

        fireEvent.click(screen.getByRole('button', { name: '수정 요청' }));

        expect(screen.getByDisplayValue('Budokan')).toBeInTheDocument();
        expect(screen.getByDisplayValue('Chiyoda')).toBeInTheDocument();
        expect(screen.getByDisplayValue('14000')).toBeInTheDocument();
    });

    it('closes the proposal form automatically after a modification request succeeds', async () => {
        renderSection({
            entityType: 'EVENT',
            entityId: 'event-1',
            initialValues: { title: 'Original Title' },
        });

        fireEvent.click(screen.getByRole('button', { name: /공인 데이터 수정 요청/ }));
        fireEvent.click(screen.getByRole('button', { name: '수정 요청' }));

        const titleInput = screen.getByDisplayValue('Original Title');
        fireEvent.change(titleInput, { target: { value: 'Corrected Title' } });
        fireEvent.click(screen.getByRole('button', { name: '요청 등록' }));

        await waitFor(() => {
            expect(mockCreateMutateAsync).toHaveBeenCalledWith({
                data: {
                    entityType: 'EVENT',
                    entityId: 'event-1',
                    proposedData: { title: 'Corrected Title' },
                    reason: undefined,
                },
            });
        });
        await waitFor(() => {
            expect(screen.queryByDisplayValue('Corrected Title')).not.toBeInTheDocument();
        });
        expect(screen.getByRole('button', { name: '수정 요청' })).toBeInTheDocument();
    });

    it('allows regular user to propose an artist profile image modification request', async () => {
        renderSection({
            entityType: 'ARTIST',
            entityId: 'artist-1',
            initialValues: { officialName: 'YOASOBI', gender: 'FEMALE' },
        });

        fireEvent.click(screen.getByRole('button', { name: /공인 데이터 수정 요청/ }));
        fireEvent.click(screen.getByRole('button', { name: '수정 요청' }));

        const fileInput = screen.getByLabelText(/프로필 이미지/) as HTMLInputElement;
        const pngFile = new File(['png-bytes'], 'new-profile.png', { type: 'image/png' });
        fireEvent.change(fileInput, { target: { files: [pngFile] } });

        fireEvent.change(screen.getByPlaceholderText('변경이 필요한 이유를 입력하세요'), {
            target: { value: '공식 이미지 교체' },
        });
        fireEvent.click(screen.getByRole('button', { name: '요청 등록' }));

        await waitFor(() => {
            expect(mockCreateImageMutateAsync).toHaveBeenCalledWith({
                artistId: 'artist-1',
                data: {
                    profileImage: pngFile,
                    reason: '공식 이미지 교체',
                },
            });
        });
        expect(mockCreateMutateAsync).not.toHaveBeenCalled();
    });

    it('submits both text and profile image modification requests together for an artist', async () => {
        renderSection({
            entityType: 'ARTIST',
            entityId: 'artist-1',
            initialValues: { officialName: 'YOASOBI', gender: 'FEMALE' },
        });

        fireEvent.click(screen.getByRole('button', { name: /공인 데이터 수정 요청/ }));
        fireEvent.click(screen.getByRole('button', { name: '수정 요청' }));

        fireEvent.change(screen.getByDisplayValue('YOASOBI'), { target: { value: 'YOASOBI Official' } });
        const pngFile = new File(['png-bytes'], 'both.png', { type: 'image/png' });
        fireEvent.change(screen.getByLabelText(/프로필 이미지/), { target: { files: [pngFile] } });
        fireEvent.click(screen.getByRole('button', { name: '요청 등록' }));

        await waitFor(() => {
            expect(mockCreateMutateAsync).toHaveBeenCalledWith({
                data: {
                    entityType: 'ARTIST',
                    entityId: 'artist-1',
                    proposedData: { officialName: 'YOASOBI Official' },
                    reason: undefined,
                },
            });
        });
        await waitFor(() => {
            expect(mockCreateImageMutateAsync).toHaveBeenCalledWith({
                artistId: 'artist-1',
                data: {
                    profileImage: pngFile,
                    reason: undefined,
                },
            });
        });
    });

    it('rejects unsupported file type or oversized image in artist modification request form', () => {
        renderSection({
            entityType: 'ARTIST',
            entityId: 'artist-1',
            initialValues: { officialName: 'YOASOBI', gender: 'FEMALE' },
        });

        fireEvent.click(screen.getByRole('button', { name: /공인 데이터 수정 요청/ }));
        fireEvent.click(screen.getByRole('button', { name: '수정 요청' }));

        const fileInput = screen.getByLabelText(/프로필 이미지/) as HTMLInputElement;

        const gifFile = new File(['gif'], 'bad.gif', { type: 'image/gif' });
        fireEvent.change(fileInput, { target: { files: [gifFile] } });
        expect(screen.queryByTitle('bad.gif')).not.toBeInTheDocument();

        const hugePng = new File(['x'], 'huge.png', { type: 'image/png' });
        Object.defineProperty(hugePng, 'size', { value: 5 * 1024 * 1024 + 1 });
        fireEvent.change(fileInput, { target: { files: [hugePng] } });
        expect(screen.queryByTitle('huge.png')).not.toBeInTheDocument();
    });

    it('renders a circular image preview for pending profileImageUrl modification requests', () => {
        mockListRequests = [
            {
                id: 'req-img-1',
                entityType: 'ARTIST',
                entityId: 'artist-1',
                authorId: 'user-2',
                authorDisplayName: '보터',
                proposedData: { profileImageUrl: 'https://cdn.example.com/artists/profiles/proposed.png' },
                reason: '고화질 프로필 변경',
                status: 'PENDING',
                trustScore: 2,
                trustCount: 2,
                requiredTrustScore: 6,
                myTrustScore: 0,
            },
        ];

        renderSection({
            entityType: 'ARTIST',
            entityId: 'artist-1',
            initialValues: { officialName: 'YOASOBI', gender: 'FEMALE' },
        });

        fireEvent.click(screen.getByRole('button', { name: /공인 데이터 수정 요청/ }));
        const previewImg = screen.getByRole('img', { name: '프로필 이미지' });
        expect(previewImg).toHaveAttribute('src', 'https://cdn.example.com/artists/profiles/proposed.png');
        expect(screen.getByText('/ 필요 +6')).toBeInTheDocument();
    });

    it('labels schedule fields of period events as start date and opening/closing times', () => {
        mockListRequests = [
            {
                id: 'req-period-1',
                entityType: 'EVENT',
                entityId: 'event-1',
                authorId: 'user-2',
                authorDisplayName: '보터',
                proposedData: { date: '2026-12-05', endDate: '2026-12-31', startTime: '10:00', endTime: '21:00' },
                status: 'PENDING',
                trustScore: 0,
                trustCount: 0,
                requiredTrustScore: 5,
                myTrustScore: 0,
            },
        ];

        renderSection({ entityType: 'EVENT', entityId: 'event-1', isPeriodEvent: true });

        fireEvent.click(screen.getByRole('button', { name: /공인 데이터 수정 요청/ }));
        for (const label of ['시작일', '종료일', '개점 시간', '폐점 시간']) {
            expect(screen.getByText(label, { exact: false })).toBeInTheDocument();
        }
        expect(screen.queryByText('개최일', { exact: false })).not.toBeInTheDocument();
    });

    it('closes the proposal form when modification request returns APPLIED immediately', async () => {
        mockCreateMutateAsync.mockResolvedValueOnce({ status: 'APPLIED' });

        renderSection({
            entityType: 'EVENT',
            entityId: 'event-1',
            initialValues: { title: 'Original Title' },
        });

        fireEvent.click(screen.getByRole('button', { name: /공인 데이터 수정 요청/ }));
        fireEvent.click(screen.getByRole('button', { name: '수정 요청' }));

        fireEvent.change(screen.getByDisplayValue('Original Title'), { target: { value: 'Admin Instant Fix' } });
        fireEvent.click(screen.getByRole('button', { name: '요청 등록' }));

        await waitFor(() => {
            expect(screen.queryByDisplayValue('Admin Instant Fix')).not.toBeInTheDocument();
        });
    });
});
