import { useGetMascotLocation } from '../api/generated/system/system';

/** 마스코트 봇의 최근 이동. 위치는 출발·도착 시각으로 계산하므로 다음 출발을 알 수 있을 만큼만 다시 조회한다. */
export function useMascotLocation() {
    const { data } = useGetMascotLocation({
        query: { staleTime: 60 * 1000, refetchInterval: 5 * 60 * 1000 },
    });
    return data?.location;
}
