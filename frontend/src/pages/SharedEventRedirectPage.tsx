import { Navigate, useParams } from 'react-router-dom';
import { SHARED_EVENT_PARAM } from '../hooks/useSharedEventDeepLink';

/** 공유 링크 `/e/:eventId` 대체 경로: 배포 환경에서는 CloudFront가 미리보기 Lambda로 보내므로 로컬 개발에서만 도달한다. */
export default function SharedEventRedirectPage() {
    const { eventId } = useParams();
    const search = eventId ? `?${new URLSearchParams({ [SHARED_EVENT_PARAM]: eventId }).toString()}` : '';
    return <Navigate to={`/${search}`} replace />;
}
