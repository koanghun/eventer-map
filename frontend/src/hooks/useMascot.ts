import { useGetMascotLocation } from '../api/generated/system/system';

/**
 * 마스코트 봇의 활동 여부와 최근 이동.
 * 위치는 출발·도착 시각으로 계산하므로 다음 출발과 활동 여부를 알 수 있을 만큼만 다시 조회한다.
 */
export function useMascot() {
    const { data, dataUpdatedAt } = useGetMascotLocation({
        // 숨긴 탭에서는 주기적 조회가 멈추므로 돌아왔을 때 다시 조회한다
        query: { staleTime: 60 * 1000, refetchInterval: 5 * 60 * 1000, refetchOnWindowFocus: true },
    });
    return { mascot: data?.mascot, location: data?.location, updatedAt: dataUpdatedAt };
}

export function useMascotLocation() {
    return useMascot().location;
}

/** 마스코트의 이름과 사진만 필요할 때. 항상 떠 있는 헤더(MascotStatus)가 받아 둔 캐시만 읽고 직접 조회하지 않는다. */
export function useMascotProfile() {
    const { data } = useGetMascotLocation({ query: { enabled: false } });
    return data?.mascot ?? data?.location;
}
