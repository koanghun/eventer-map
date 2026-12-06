-- name: ClaimInboundEmail :one
-- 새 메일이거나 처리가 중단·실패한(RECEIVED/FAILED) 메일이고 시도 횟수가 max_attempts 미만이면
-- attempts를 늘리고 RECEIVED 행을 반환한다. 그 밖에는 행을 반환하지 않는다(sql.ErrNoRows).
-- 진행 중인 RECEIVED 행을 다시 잡지 않도록 동시 실행 1을 전제로 한다.
INSERT INTO inbound_emails (message_id, source, from_address, received_at)
VALUES (sqlc.arg('message_id'), sqlc.narg('source'), sqlc.arg('from_address'), sqlc.arg('received_at'))
ON CONFLICT (message_id) DO UPDATE
SET status = 'RECEIVED', attempts = inbound_emails.attempts + 1, error = NULL, updated_at = NOW()
WHERE inbound_emails.status IN ('RECEIVED', 'FAILED')
  AND inbound_emails.attempts < sqlc.arg('max_attempts')::int
RETURNING *;

-- name: UpdateInboundEmailResult :exec
-- AI 사용량은 RecordInboundEmailAIUsage가 누적하므로 여기서 쓰지 않는다.
UPDATE inbound_emails
SET
    status = $2,
    items_total = $3,
    items_created = $4,
    review_payload = $5,
    error = $6,
    updated_at = NOW()
WHERE id = $1;

-- name: RecordInboundEmailAIUsage :exec
-- AI 호출 직후마다 메일별 사용량과 일일 사용량을 함께 누적한다.
WITH mail AS (
    UPDATE inbound_emails
    SET
        ai_calls = ai_calls + sqlc.arg('calls')::int,
        ai_input_tokens = ai_input_tokens + sqlc.arg('input_tokens')::int,
        ai_output_tokens = ai_output_tokens + sqlc.arg('output_tokens')::int,
        updated_at = NOW()
    WHERE id = sqlc.arg('inbound_email_id')
)
INSERT INTO ingest_ai_daily_usage (usage_date, calls, input_tokens, output_tokens)
VALUES (sqlc.arg('usage_date')::date, sqlc.arg('calls')::int, sqlc.arg('input_tokens')::int, sqlc.arg('output_tokens')::int)
ON CONFLICT (usage_date) DO UPDATE
SET
    calls = ingest_ai_daily_usage.calls + EXCLUDED.calls,
    input_tokens = ingest_ai_daily_usage.input_tokens + EXCLUDED.input_tokens,
    output_tokens = ingest_ai_daily_usage.output_tokens + EXCLUDED.output_tokens,
    updated_at = NOW();

-- name: GetIngestAIDailyCalls :one
SELECT COALESCE((SELECT calls FROM ingest_ai_daily_usage WHERE usage_date = sqlc.arg('usage_date')::date), 0)::int AS calls;

-- name: ListEventSourceRefs :many
SELECT *
FROM event_source_refs
WHERE source = $1
  AND external_id = ANY(sqlc.arg('external_ids')::varchar[]);

-- name: CreateEventSourceRef :exec
INSERT INTO event_source_refs (source, external_id, event_id, inbound_email_id)
VALUES ($1, $2, $3, $4)
ON CONFLICT (source, external_id) DO NOTHING;
