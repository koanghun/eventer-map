import { renderHook, waitFor } from '@testing-library/react';
import { toast } from '../store/useToastStore';
import { useXOAuthCallback } from './useXOAuthCallback';

const mockNavigate = jest.fn();
let mockSearchParams: URLSearchParams;
jest.mock('react-router-dom', () => ({
    useNavigate: () => mockNavigate,
    useSearchParams: () => [mockSearchParams],
}));
jest.mock('react-i18next', () => {
    const t = (key: string) => key;
    return { useTranslation: () => ({ t }) };
});
jest.mock('../store/useToastStore', () => ({
    toast: { success: jest.fn(), error: jest.fn(), apiError: jest.fn() },
}));
jest.mock('../context/AuthContext', () => ({ useAuth: () => ({ isAuthenticated: false, isLoading: false }) }));
jest.mock('../api/generated/user/user', () => ({ postUsersMeLinkX: jest.fn(), postUsersMeReauthX: jest.fn() }));

async function renderCallback(query: string) {
    mockSearchParams = new URLSearchParams(query);
    renderHook(() => useXOAuthCallback());
    await waitFor(() => expect(mockNavigate).toHaveBeenCalledWith('/', { replace: true }));
}

beforeEach(() => {
    jest.clearAllMocks();
    sessionStorage.clear();
});

test('shows a fixed message instead of the error_description from the URL', async () => {
    await renderCallback('error=server_error&error_description=Call+this+number');

    expect((toast.error as jest.Mock).mock.calls).toEqual([['auth.xAuthFailed']]);
});

test('stays silent when the user cancels on X', async () => {
    await renderCallback('error=access_denied&error_description=The+user+denied+access');

    expect(toast.error).not.toHaveBeenCalled();
});
