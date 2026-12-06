import { act, renderHook } from '@testing-library/react';
import { useAnimationClock } from './useAnimationClock';

describe('useAnimationClock', () => {
    let frames: FrameRequestCallback[] = [];

    beforeEach(() => {
        frames = [];
        jest.spyOn(window, 'requestAnimationFrame').mockImplementation((cb) => {
            frames.push(cb);
            return frames.length;
        });
        jest.spyOn(window, 'cancelAnimationFrame').mockImplementation(() => {});
        jest.spyOn(performance, 'now').mockReturnValue(1000);
    });

    afterEach(() => jest.restoreAllMocks());

    const runFrame = (timestamp: number) => act(() => frames.shift()?.(timestamp));

    it('never goes negative when the frame timestamp precedes the start time', () => {
        const { result } = renderHook(() => useAnimationClock(true, 500));

        runFrame(990);
        expect(result.current).toBe(0);

        runFrame(1200);
        expect(result.current).toBe(210);

        runFrame(2000);
        expect(result.current).toBe(500);
        expect(frames).toHaveLength(0);
    });

    it('does not advance while paused', () => {
        const { result } = renderHook(() => useAnimationClock(false, 500));
        expect(frames).toHaveLength(0);
        expect(result.current).toBe(0);
    });
});
