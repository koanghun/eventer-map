import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import '@testing-library/jest-dom';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { I18nextProvider } from 'react-i18next';
import i18n from '../../i18n/config';
import ArtistFormPane from './ArtistFormPane';

jest.mock('../../api/generated/artists/artists', () => ({
    ...jest.requireActual('../../api/generated/artists/artists'),
    usePostArtists: () => ({
        mutateAsync: jest.fn(),
        isPending: false,
    }),
}));

describe('ArtistFormPane layout overflow regression', () => {
    const originalCreateObjectURL = URL.createObjectURL;
    const originalRevokeObjectURL = URL.revokeObjectURL;

    beforeAll(() => {
        if (typeof globalThis.ResizeObserver === 'undefined') {
            globalThis.ResizeObserver = class {
                observe() {}
                unobserve() {}
                disconnect() {}
            } as unknown as typeof ResizeObserver;
        }
    });

    beforeEach(async () => {
        jest.clearAllMocks();
        await i18n.changeLanguage('ja');
        URL.createObjectURL = jest.fn().mockReturnValue('blob:artist-preview');
        URL.revokeObjectURL = jest.fn();
    });

    afterEach(() => {
        cleanup();
        URL.createObjectURL = originalCreateObjectURL;
        URL.revokeObjectURL = originalRevokeObjectURL;
    });

    const renderPane = (initialName = 'アイドルマスターシンデレラガールズ') => {
        const queryClient = new QueryClient({
            defaultOptions: { queries: { retry: false } },
        });
        return render(
            <QueryClientProvider client={queryClient}>
                <I18nextProvider i18n={i18n}>
                    <ArtistFormPane
                        initialName={initialName}
                        onBack={jest.fn()}
                        onCreated={jest.fn()}
                    />
                </I18nextProvider>
            </QueryClientProvider>
        );
    };

    it('overrides Radix ScrollArea Viewport display:table wrapper and constrains long filenames without stretching sibling inputs', () => {
        renderPane();
        const longFileName =
            '7gc6QCR39zHOwjmTw2nfibBsX5UHiBKTpOmwiFbjfXTUMQssE0qST0mqUYZ1234567890.png';
        const file = new File(['img'], longFileName, { type: 'image/png' });

        const fileInput = screen.getByLabelText(/プロフィール画像/);
        fireEvent.change(fileInput, { target: { files: [file] } });

        // Viewport must override Radix's inline display:table wrapper to block so long text cannot widen the entire form column
        const viewport = screen.getByTestId('scroll-area-viewport');
        expect(viewport).toHaveClass('[&>div]:!block');

        // Header title text must truncate inside a min-w-0 heading
        const heading = screen.getByRole('heading', { level: 2 });
        expect(heading).toHaveClass('min-w-0');

        // Filename preview must truncate cleanly and expose full name via title tooltip
        const fileNameSpan = screen.getByTitle(longFileName);
        expect(fileNameSpan).toHaveTextContent(longFileName);
        expect(fileNameSpan).toHaveClass('truncate');

        // Form inputs must include min-w-0 to avoid native size=20 intrinsic min-width overflow in narrow flex/grid rows
        const longUnbrokenValue = 'A'.repeat(120);
        const officialNameInput = screen.getByLabelText(/公式名称/);
        const hiraganaInput = screen.getByLabelText(/ひらがな/);
        const disambiguationInput = screen.getByLabelText(/所属/);

        fireEvent.change(officialNameInput, { target: { value: longUnbrokenValue } });
        fireEvent.change(hiraganaInput, { target: { value: longUnbrokenValue } });

        expect(officialNameInput).toHaveValue(longUnbrokenValue);
        expect(officialNameInput).toHaveClass('min-w-0');
        expect(hiraganaInput).toHaveClass('min-w-0');
        expect(disambiguationInput).toHaveClass('min-w-0');
    });
});
