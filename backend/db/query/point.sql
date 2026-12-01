-- name: AwardUserPoints :execrows
-- (user_id, action, target_id)당 1회만 지급합니다. 이미 지급된 경우 0을 반환합니다.
WITH inserted AS (
    INSERT INTO user_point_ledger (user_id, action, target_id, exp_delta, token_delta)
    VALUES (@user_id, @action, @target_id, @exp_delta, @token_delta)
    ON CONFLICT (user_id, action, target_id) DO NOTHING
    RETURNING user_id, exp_delta, token_delta
)
UPDATE users u
SET experience = u.experience + i.exp_delta,
    tokens = u.tokens + i.token_delta
FROM inserted i
WHERE u.id = i.user_id;

-- name: RevokeUserPoints :execrows
-- 대상의 지급 내역을 지우고 잔액을 회수합니다. user_id가 NULL이면 대상 기준 전체 회수(콘텐츠 삭제).
-- 이미 소모한 울트라 오렌지(tokens)는 음수 잔액(빚)으로 남아 다음 지급분에서 차감됩니다.
WITH removed AS (
    DELETE FROM user_point_ledger l
    WHERE l.action = @action
      AND l.target_id = ANY(@target_ids::uuid[])
      AND (sqlc.narg('user_id')::uuid IS NULL OR l.user_id = sqlc.narg('user_id')::uuid)
    RETURNING l.user_id, l.exp_delta, l.token_delta
), totals AS (
    SELECT user_id, SUM(exp_delta)::int AS exp_total, SUM(token_delta)::int AS token_total
    FROM removed
    GROUP BY user_id
)
UPDATE users u
SET experience = GREATEST(u.experience - t.exp_total, 0),
    tokens = u.tokens - t.token_total
FROM totals t
WHERE u.id = t.user_id;

-- name: SpendUserTokens :execrows
-- 잔액이 충분할 때만 울트라 오렌지(tokens)를 차감합니다. 잔액 부족이면 0을 반환합니다.
UPDATE users
SET tokens = tokens - sqlc.arg('amount')::int
WHERE id = sqlc.arg('user_id') AND tokens >= sqlc.arg('amount')::int;
