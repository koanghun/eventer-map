-- 000023의 원장을 다시 만들고, 현재 원본 행을 모두 지급된 것으로 채운다.
-- up에서 소급 지급한 잔액은 되돌리지 않는다(지급 기록이 없어 구분할 수 없음). created_at은 롤백 시각이다.
CREATE TABLE user_point_ledger (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    action VARCHAR NOT NULL,
    target_id UUID NOT NULL,
    exp_delta INTEGER NOT NULL,
    token_delta INTEGER NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, action, target_id)
);

CREATE INDEX idx_user_point_ledger_action_target ON user_point_ledger (action, target_id);

INSERT INTO user_point_ledger (user_id, action, target_id, exp_delta, token_delta)
SELECT user_id, action, target_id, amount, amount
FROM (
    SELECT 'CREATE_EVENT' AS action, id AS target_id, author_id AS user_id, 30 AS amount FROM events WHERE author_id IS NOT NULL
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
) AS current_actions;
