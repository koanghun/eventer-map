import { fireEvent, render, screen } from '@testing-library/react';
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

const mockCreateMutate = jest.fn();

jest.mock('../../api/generated/modification-requests/modification-requests', () => ({
    ...jest.requireActual('../../api/generated/modification-requests/modification-requests'),
    useListModificationRequests: () => ({
        data: { requests: [] },
        isLoading: false,
    }),
    useCreateModificationRequest: (options?: any) => ({
        isPending: false,
        mutate: (vars: any) => {
            mockCreateMutate(vars);
            options?.mutation?.onSuccess?.();
        },
    }),
    useVoteModificationRequestTrust: () => ({ isPending: false, mutate: jest.fn() }),
    useDeleteModificationRequest: () => ({ isPending: false, mutate: jest.fn() }),
    useApplyModificationRequest: () => ({ isPending: false, mutate: jest.fn() }),
}));

describe('ModificationRequestsSection', () => {
    beforeEach(async () => {
        jest.clearAllMocks();
        await i18n.changeLanguage('ko');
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

    it('closes the proposal form automatically after a modification request succeeds', () => {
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

        expect(mockCreateMutate).toHaveBeenCalledWith({
            data: {
                entityType: 'EVENT',
                entityId: 'event-1',
                proposedData: { title: 'Corrected Title' },
                reason: undefined,
            },
        });
        expect(screen.queryByDisplayValue('Corrected Title')).not.toBeInTheDocument();
        expect(screen.getByRole('button', { name: '수정 요청' })).toBeInTheDocument();
    });
});
