import type { ReactNode } from 'react';
import { renderHook } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { getGetMascotLocationQueryKey } from '../api/generated/system/system';
import { useMascotProfile } from './useMascot';

const mockRequest = jest.fn();
jest.mock('../lib/axios', () => ({ customInstance: (...args: unknown[]) => mockRequest(...args) }));

function setup(cached?: unknown) {
    const client = new QueryClient();
    if (cached) client.setQueryData(getGetMascotLocationQueryKey(), cached, { updatedAt: 1 });
    const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>;
    return renderHook(() => useMascotProfile(), { wrapper }).result.current;
}

it('reads the mascot from the cache and never requests it', () => {
    expect(setup({ mascot: { displayName: 'イベマちゃん', isActive: false } })?.displayName).toBe('イベマちゃん');
    expect(setup()).toBeUndefined();
    expect(mockRequest).not.toHaveBeenCalled();
});
