DROP INDEX IF EXISTS uq_user_notifications_report;
DROP INDEX IF EXISTS uq_user_notifications_source;
DELETE FROM user_notifications WHERE kind = 'REPORT';
ALTER TABLE user_notifications ADD CONSTRAINT uq_user_notifications_source
    UNIQUE NULLS NOT DISTINCT (recipient_id, thread_id, reply_id);
ALTER TABLE user_notifications DROP CONSTRAINT chk_user_notifications_kind;
ALTER TABLE user_notifications ADD CONSTRAINT chk_user_notifications_kind
    CHECK (kind IN ('THREAD_REPLY', 'MENTION'));

DROP TABLE IF EXISTS content_reports;
