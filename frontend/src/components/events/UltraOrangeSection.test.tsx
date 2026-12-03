import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import '@testing-library/jest-dom';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { I18nextProvider } from 'react-i18next';
import i18n from '../../i18n/config';
import UltraOrangeSection from './UltraOrangeSection';
import { toast } from '../../store/useToastStore';

let mockAuth: { isAuthenticated: boolean; user: { tokens?: number; role?: string } | null; refreshUser: jest.Mock };
jest.mock('../../context/AuthContext', () => ({
    useAuth: () => mockAuth,
}));

const mockMutate = jest.fn();
let mockMutationOptions: { mutation?: { onSuccess?: (data: unknown) => void } } = {};
jest.mock('../../api/generated/events/events', () => ({
    ...jest.requireActual('../../api/generated/events/events'),
    usePostEventsEventIdUltraOrange: (options: typeof mockMutationOptions) => {
        mockMutationOptions = options;
        return { isPending: false, mutate: mockMutate };
    },
}));

describe('UltraOrangeSection', () => {
    beforeEach(async () => {
        jest.clearAllMocks();
        mockAuth = { isAuthenticated: true, user: { tokens: 7 }, refreshUser: jest.fn().mockResolvedValue(undefined) };
        await i18n.changeLanguage('ko');
    });
    afterEach(cleanup);

    const renderSection = (props: Partial<React.ComponentProps<typeof UltraOrangeSection>> = {}) =>
        render(
            <QueryClientProvider client={new QueryClient()}>
                <I18nextProvider i18n={i18n}>
                    <UltraOrangeSection eventId="evt-1" activeCount={0} isApproved {...props} />
                </I18nextProvider>
            </QueryClientProvider>
        );

    const openDialog = () => fireEvent.click(screen.getByRole('button', { name: 'UO 꺾기' }));

    it('asks guests to log in instead of opening the dialog', () => {
        mockAuth = { isAuthenticated: false, user: null, refreshUser: jest.fn() };
        const info = jest.spyOn(toast, 'info');
        renderSection();

        openDialog();
        expect(info).toHaveBeenCalled();
        expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    });

    it('snaps the chosen amount, capped by the balance, at 10 minutes per UO', () => {
        renderSection();
        openDialog();
        expect(mockAuth.refreshUser).toHaveBeenCalled();
        expect(screen.getByText('빛나는 시간 +10분')).toBeInTheDocument();

        fireEvent.click(screen.getByRole('button', { name: '5' }));
        expect(screen.getByText('빛나는 시간 +50분')).toBeInTheDocument();
        fireEvent.click(screen.getByRole('button', { name: '5개 꺾기' }));
        expect(mockMutate).toHaveBeenCalledWith({ eventId: 'evt-1', data: { amount: 5 } });

        fireEvent.change(screen.getByLabelText('꺾을 개수'), { target: { value: '999' } });
        expect(screen.getByLabelText('꺾을 개수')).toHaveValue(7);
        expect(screen.getByText('빛나는 시간 +1시간 10분')).toBeInTheDocument();
        expect(screen.getByRole('button', { name: '늘리기' })).toBeDisabled();
    });

    it('lets admins snap up to the per-use cap regardless of balance', () => {
        mockAuth = { isAuthenticated: true, user: { tokens: 0, role: 'ADMIN' }, refreshUser: jest.fn().mockResolvedValue(undefined) };
        renderSection();
        openDialog();

        expect(screen.getByText('보유 무제한')).toBeInTheDocument();
        expect(screen.queryByText(/꺾을 수 있는 UO가 없습니다/)).not.toBeInTheDocument();
        fireEvent.change(screen.getByLabelText('꺾을 개수'), { target: { value: '999' } });
        expect(screen.getByLabelText('꺾을 개수')).toHaveValue(100);
        fireEvent.click(screen.getByRole('button', { name: '100개 꺾기' }));
        expect(mockMutate).toHaveBeenCalledWith({ eventId: 'evt-1', data: { amount: 100 } });
    });

    it('shows a negative balance as-is and blocks snapping', () => {
        mockAuth = { isAuthenticated: true, user: { tokens: -2 }, refreshUser: jest.fn().mockResolvedValue(undefined) };
        renderSection();
        openDialog();

        expect(screen.getByText('보유 -2')).toHaveClass('text-destructive');
        expect(screen.getByText('-2')).toHaveClass('text-destructive');
        expect(screen.getByText(/꺾을 수 있는 UO가 없습니다/)).toBeInTheDocument();
        expect(screen.queryByRole('button', { name: /개 꺾기$/ })).not.toBeInTheDocument();
    });

    it('plays the snap glow after a successful snap and clears it when the animation ends', () => {
        renderSection();
        expect(screen.queryByTestId('uo-snap-burst')).not.toBeInTheDocument();

        act(() => {
            mockMutationOptions.mutation?.onSuccess?.({ eventId: 'evt-1', ultraOrangeCount: 3, ultraOrangeExpiresAt: '2026-12-02T03:00:00Z', remainingUltraOranges: 4 });
        });
        const burst = screen.getByTestId('uo-snap-burst');
        expect(iconLit()).toBe('true');
        expect(screen.getByRole('button', { name: 'UO 꺾기' })).toHaveClass('uo-button-flash');

        fireEvent.animationEnd(burst);
        expect(screen.queryByTestId('uo-snap-burst')).not.toBeInTheDocument();
        expect(screen.getByRole('button', { name: 'UO 꺾기' })).not.toHaveClass('uo-button-flash');
    });

    const iconLit = () => screen.getByTestId('uo-socket').getAttribute('data-lit');

    it('shows an unlit stick and the balance chip when no effect is active', () => {
        renderSection();
        expect(iconLit()).toBe('false');
        expect(screen.getByText('보유 7')).toBeInTheDocument();
        expect(screen.queryByTestId('uo-remaining-bar')).not.toBeInTheDocument();
    });

    it('lights up and shows status plus a remaining-time bar while active', () => {
        // UO 4개 = 최대 40분, 20분 남음 → 바 50%
        const expiresAt = new Date(Date.now() + 20 * 60_000).toISOString();
        renderSection({ activeCount: 4, expiresAt });

        expect(iconLit()).toBe('true');
        const button = screen.getByRole('button', { name: 'UO 꺾기' });
        expect(button).toHaveAccessibleDescription(/UO 4개 · .*까지 빛남/);
        const width = parseFloat(screen.getByTestId('uo-remaining-bar').style.width);
        expect(width).toBeGreaterThan(49);
        expect(width).toBeLessThanOrEqual(50);
    });

    it('turns off immediately once the effect has expired', () => {
        renderSection({ activeCount: 4, expiresAt: new Date(Date.now() - 1000).toISOString() });
        expect(iconLit()).toBe('false');
        expect(screen.queryByText(/까지 빛남/)).not.toBeInTheDocument();
        expect(screen.queryByTestId('uo-remaining-bar')).not.toBeInTheDocument();
    });

    it.each([
        ['pending', { isApproved: false }, '승인된 이벤트에만 UO를 꺾을 수 있어요'],
        ['ended', { eventEndsAt: new Date(Date.now() - 60_000).toISOString() }, '종료된 이벤트예요'],
    ])('disables snapping for a %s event and explains why', (_label, props, reason) => {
        renderSection(props);
        const button = screen.getByRole('button', { name: 'UO 꺾기' });
        expect(button).toBeDisabled();
        expect(button).toHaveAccessibleDescription(reason);

        fireEvent.click(button);
        expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    });

    it('keeps snapping enabled for an approved event that has not ended', () => {
        renderSection({ eventEndsAt: new Date(Date.now() + 60 * 60_000).toISOString() });
        expect(screen.getByRole('button', { name: 'UO 꺾기' })).toBeEnabled();
    });
});
