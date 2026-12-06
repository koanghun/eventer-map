import { downloadFile } from './download';

describe('downloadFile', () => {
    const originalCreate = URL.createObjectURL;
    const originalRevoke = URL.revokeObjectURL;

    beforeEach(() => {
        jest.useFakeTimers();
        URL.createObjectURL = jest.fn(() => 'blob:file');
        URL.revokeObjectURL = jest.fn();
    });

    afterEach(() => {
        jest.useRealTimers();
        URL.createObjectURL = originalCreate;
        URL.revokeObjectURL = originalRevoke;
        jest.restoreAllMocks();
    });

    it('clicks a named download link and revokes the URL only after a delay', () => {
        const click = jest.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
            expect(this.download).toBe('recap.gif');
            expect(this.href).toBe('blob:file');
        });

        downloadFile(new File(['x'], 'recap.gif', { type: 'image/gif' }));

        expect(click).toHaveBeenCalledTimes(1);
        jest.advanceTimersByTime(1000);
        expect(URL.revokeObjectURL).not.toHaveBeenCalled();
        jest.advanceTimersByTime(10_000);
        expect(URL.revokeObjectURL).toHaveBeenCalledWith('blob:file');
    });
});
