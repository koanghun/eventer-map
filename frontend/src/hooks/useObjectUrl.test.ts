import { renderHook } from '@testing-library/react';
import { useObjectUrl } from './useObjectUrl';

describe('useObjectUrl', () => {
    const originalCreateObjectURL = URL.createObjectURL;
    const originalRevokeObjectURL = URL.revokeObjectURL;

    afterEach(() => {
        URL.createObjectURL = originalCreateObjectURL;
        URL.revokeObjectURL = originalRevokeObjectURL;
    });

    it('creates an object URL for a Blob and revokes it on change and unmount', () => {
        const createSpy = jest
            .fn()
            .mockReturnValueOnce('blob:first')
            .mockReturnValueOnce('blob:second');
        const revokeSpy = jest.fn();

        URL.createObjectURL = createSpy;
        URL.revokeObjectURL = revokeSpy;

        const file1 = new Blob(['a'], { type: 'image/png' });
        const file2 = new Blob(['b'], { type: 'image/png' });

        const { result, rerender, unmount } = renderHook(
            ({ file }: { file: Blob | undefined }) => useObjectUrl(file),
            { initialProps: { file: undefined as Blob | undefined } }
        );

        expect(result.current).toBeNull();
        expect(createSpy).not.toHaveBeenCalled();

        rerender({ file: file1 });
        expect(result.current).toBe('blob:first');
        expect(createSpy).toHaveBeenCalledWith(file1);

        rerender({ file: file2 });
        expect(revokeSpy).toHaveBeenCalledWith('blob:first');
        expect(result.current).toBe('blob:second');
        expect(createSpy).toHaveBeenCalledWith(file2);

        unmount();
        expect(revokeSpy).toHaveBeenCalledWith('blob:second');
    });
});
