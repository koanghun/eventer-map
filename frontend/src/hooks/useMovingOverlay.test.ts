import { act, renderHook } from '@testing-library/react';
import { useMovingOverlay } from './useMovingOverlay';

it('moves the overlay without changing the position prop', () => {
    const overlay = { draw: jest.fn() } as unknown as google.maps.OverlayView & { position?: unknown };
    const { result, rerender } = renderHook(({ lat }) => useMovingOverlay(lat, 139), { initialProps: { lat: 35 } });
    const first = result.current.initialPosition;
    act(() => result.current.onLoad(overlay));

    rerender({ lat: 36 });

    expect(result.current.initialPosition).toBe(first);
    expect(overlay.position).toEqual({ lat: 36, lng: 139 });
    expect(overlay.draw).toHaveBeenCalledTimes(1);
});
