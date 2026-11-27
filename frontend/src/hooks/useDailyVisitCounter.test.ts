import React from 'react';
import { render, screen, waitFor } from '@testing-library/react';
import '@testing-library/jest-dom';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { customInstance } from '../lib/axios';
import {
    resetDailyVisitCounterState,
    useDailyVisitCounter,
} from './useDailyVisitCounter';

jest.mock('../lib/axios', () => ({
    customInstance: jest.fn(),
}));

const mockedCustomInstance = customInstance as jest.MockedFunction<typeof customInstance>;

function CounterConsumer() {
    const count = useDailyVisitCounter();
    return React.createElement('span', { 'data-testid': 'visit-count' }, String(count));
}

describe('useDailyVisitCounter', () => {
    beforeEach(() => {
        jest.clearAllMocks();
        sessionStorage.clear();
        resetDailyVisitCounterState();
    });

    it('fires POST /visits only once under StrictMode double-mount and updates count without GET /visits', async () => {
        mockedCustomInstance.mockResolvedValue({ count: 17 });
        const queryClient = new QueryClient({
            defaultOptions: { queries: { retry: false } },
        });

        render(
            React.createElement(
                React.StrictMode,
                null,
                React.createElement(
                    QueryClientProvider,
                    { client: queryClient },
                    React.createElement(CounterConsumer)
                )
            )
        );

        await waitFor(() => {
            expect(screen.getByTestId('visit-count')).toHaveTextContent('17');
        });

        expect(mockedCustomInstance).toHaveBeenCalledTimes(1);
        expect(mockedCustomInstance).toHaveBeenCalledWith(
            expect.objectContaining({ url: '/visits', method: 'POST' }),
            undefined
        );

        const today = new Date().toISOString().split('T')[0];
        expect(sessionStorage.getItem(`hasVisited_${today}`)).toBe('true');
    });

    it('uses GET /visits without POST /visits for returning visitors today', async () => {
        const today = new Date().toISOString().split('T')[0];
        sessionStorage.setItem(`hasVisited_${today}`, 'true');
        mockedCustomInstance.mockResolvedValue({ count: 42 });

        const queryClient = new QueryClient({
            defaultOptions: { queries: { retry: false } },
        });

        render(
            React.createElement(
                QueryClientProvider,
                { client: queryClient },
                React.createElement(CounterConsumer)
            )
        );

        await waitFor(() => {
            expect(screen.getByTestId('visit-count')).toHaveTextContent('42');
        });

        expect(mockedCustomInstance).toHaveBeenCalledTimes(1);
        expect(mockedCustomInstance).toHaveBeenCalledWith(
            expect.objectContaining({ url: '/visits', method: 'GET' }),
            undefined
        );
    });

    it('clears the in-flight guard on POST error so a subsequent mount can retry', async () => {
        const errorSpy = jest.spyOn(console, 'error').mockImplementation(() => {});
        mockedCustomInstance.mockRejectedValueOnce(new Error('network fail'));
        mockedCustomInstance.mockResolvedValueOnce({ count: 9 });

        const queryClient = new QueryClient({
            defaultOptions: { queries: { retry: false } },
        });

        const { unmount } = render(
            React.createElement(
                QueryClientProvider,
                { client: queryClient },
                React.createElement(CounterConsumer)
            )
        );

        await waitFor(() => {
            expect(mockedCustomInstance).toHaveBeenCalledTimes(1);
        });
        unmount();

        render(
            React.createElement(
                QueryClientProvider,
                { client: queryClient },
                React.createElement(CounterConsumer)
            )
        );

        await waitFor(() => {
            expect(screen.getByTestId('visit-count')).toHaveTextContent('9');
        });
        expect(mockedCustomInstance).toHaveBeenCalledTimes(2);
        errorSpy.mockRestore();
    });

    it('falls back gracefully when sessionStorage throws', async () => {
        const getItemSpy = jest.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
            throw new Error('storage disabled');
        });
        const setItemSpy = jest.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
            throw new Error('storage disabled');
        });
        mockedCustomInstance.mockResolvedValue({ count: 5 });

        const queryClient = new QueryClient({
            defaultOptions: { queries: { retry: false } },
        });

        render(
            React.createElement(
                QueryClientProvider,
                { client: queryClient },
                React.createElement(CounterConsumer)
            )
        );

        await waitFor(() => {
            expect(screen.getByTestId('visit-count')).toHaveTextContent('5');
        });
        expect(mockedCustomInstance).toHaveBeenCalledTimes(1);

        getItemSpy.mockRestore();
        setItemSpy.mockRestore();
    });
});
