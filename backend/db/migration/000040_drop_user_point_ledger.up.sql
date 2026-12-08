-- 포인트 원장(user_point_ledger)을 없앤다. 이후 지급·회수는 원본 행(작성 콘텐츠, 참가, 평가, 투표, 추천)의
-- 생성·삭제·상태 전환으로 판정한다(service/points.go). 원본 행이 있으면 지급된 것으로 보므로,
-- 000023 이전에 만들어져 원장에 지급 기록이 없는 원본 행의 포인트를 먼저 소급 지급한다.
-- 지급량은 service.pointRewards와 같다. 경험치와 토큰(UO)을 같은 양만큼 지급한다.
WITH current_actions (action, target_id, user_id, amount) AS (
    SELECT 'CREATE_EVENT', id, author_id, 30 FROM events WHERE author_id IS NOT NULL
    UNION ALL SELECT 'CREATE_ARTIST', id, author_id, 20 FROM artists WHERE author_id IS NOT NULL
    UNION ALL SELECT 'CREATE_VENUE', id, author_id, 20 FROM venues WHERE author_id IS NOT NULL
    UNION ALL SELECT 'CREATE_MODIFICATION_REQUEST', id, author_id, 10 FROM modification_requests WHERE author_id IS NOT NULL
    UNION ALL SELECT 'CREATE_THREAD', id, author_id, 5 FROM event_threads WHERE author_id IS NOT NULL
    UNION ALL SELECT 'ATTEND_EVENT', event_id, user_id, 5 FROM event_user_actions WHERE status = 2
    UNION ALL SELECT 'RATE_EVENT', event_id, user_id, 3 FROM user_event_ratings
    UNION ALL SELECT 'VOTE_MODIFICATION_REQUEST', request_id, user_id, 2 FROM modification_request_votes
    UNION ALL SELECT 'VOTE_CREDIT', event_id, user_id, 2 FROM event_credit_votes
    UNION ALL SELECT 'VOTE_CREDIT', artist_id, user_id, 2 FROM artist_credit_votes
    UNION ALL SELECT 'VOTE_CREDIT', venue_id, user_id, 2 FROM venue_credit_votes
    UNION ALL SELECT 'RECOMMEND_THREAD', thread_id, user_id, 1 FROM thread_recommendations
), unpaid AS (
    SELECT c.user_id, SUM(c.amount)::int AS total
    FROM current_actions c
    WHERE NOT EXISTS (
        SELECT 1 FROM user_point_ledger l
        WHERE l.user_id = c.user_id AND l.action = c.action AND l.target_id = c.target_id
    )
    GROUP BY c.user_id
)
UPDATE users u
SET experience = u.experience + p.total,
    tokens = u.tokens + p.total
FROM unpaid p
WHERE u.id = p.user_id;

DROP TABLE user_point_ledger;
