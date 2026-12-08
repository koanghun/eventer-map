-- name: AwardUserPoints :exec
-- 경험치와 토큰(UO)을 같은 양만큼 지급합니다.
UPDATE users
SET experience = experience + sqlc.arg('amount')::int,
    tokens = tokens + sqlc.arg('amount')::int
WHERE id = sqlc.arg('user_id');

-- name: RevokeUserPoints :exec
-- user_ids의 항목마다 amount씩 회수합니다(같은 유저가 여러 번 나오면 그 횟수만큼).
-- 경험치는 0 아래로 내려가지 않고, 이미 소모한 UO(tokens)는 음수 잔액(빚)으로 남아 다음 지급분에서 차감됩니다.
WITH totals AS (
    SELECT r.user_id, COUNT(*)::int AS times
    FROM unnest(sqlc.arg('user_ids')::uuid[]) AS r(user_id)
    GROUP BY r.user_id
)
UPDATE users u
SET experience = GREATEST(u.experience - sqlc.arg('amount')::int * t.times, 0),
    tokens = u.tokens - sqlc.arg('amount')::int * t.times
FROM totals t
WHERE u.id = t.user_id;

-- name: SpendUserTokens :execrows
-- 잔액이 충분할 때만 울트라 오렌지(tokens)를 차감합니다. 잔액 부족이면 0을 반환합니다.
UPDATE users
SET tokens = tokens - sqlc.arg('amount')::int
WHERE id = sqlc.arg('user_id') AND tokens >= sqlc.arg('amount')::int;
