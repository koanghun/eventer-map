-- 스레드·답글 신고. 대상 글이 지워져도 신고 기록이 남도록 본문 사본을 두고 대상 ID는 SET NULL
CREATE TABLE content_reports (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    reporter_id UUID REFERENCES users(id) ON DELETE SET NULL,
    target_kind VARCHAR NOT NULL CONSTRAINT chk_content_reports_target_kind
        CHECK (target_kind IN ('THREAD', 'REPLY')),
    -- 답글 신고도 부모 스레드를 함께 기록한다 (관리자 화면에서 이벤트로 이동)
    thread_id UUID REFERENCES event_threads(id) ON DELETE SET NULL,
    reply_id UUID REFERENCES event_thread_replies(id) ON DELETE SET NULL,
    target_author_id UUID REFERENCES users(id) ON DELETE SET NULL,
    target_content TEXT NOT NULL,
    reason VARCHAR NOT NULL CONSTRAINT chk_content_reports_reason
        CHECK (reason IN ('SPAM', 'HARASSMENT', 'PERSONAL_INFO', 'INAPPROPRIATE', 'OTHER')),
    note TEXT NOT NULL DEFAULT '' CONSTRAINT chk_content_reports_note_length
        CHECK (char_length(note) <= 500),
    status VARCHAR NOT NULL DEFAULT 'OPEN' CONSTRAINT chk_content_reports_status
        CHECK (status IN ('OPEN', 'RESOLVED', 'DISMISSED')),
    resolved_by UUID REFERENCES users(id) ON DELETE SET NULL,
    resolved_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_content_reports_thread_target CHECK (target_kind = 'REPLY' OR reply_id IS NULL)
);

-- 같은 유저는 같은 글을 한 번만 신고한다 (대상이 지워져 NULL이 되면 충돌하지 않음)
CREATE UNIQUE INDEX uq_content_reports_thread ON content_reports (reporter_id, thread_id) WHERE target_kind = 'THREAD';
CREATE UNIQUE INDEX uq_content_reports_reply ON content_reports (reporter_id, reply_id) WHERE target_kind = 'REPLY';
-- 관리자 목록: 상태별 최신순 커서
CREATE INDEX idx_content_reports_status ON content_reports (status, created_at DESC, id DESC);
-- 글 삭제 시 미처리 신고 일괄 처리 + SET NULL 가속
CREATE INDEX idx_content_reports_thread ON content_reports (thread_id);
CREATE INDEX idx_content_reports_reply ON content_reports (reply_id) WHERE reply_id IS NOT NULL;
-- 봇 24시간 신고 수 집계 + 탈퇴 시 SET NULL 가속
CREATE INDEX idx_content_reports_reporter ON content_reports (reporter_id, created_at);
CREATE INDEX idx_content_reports_target_author ON content_reports (target_author_id);
CREATE INDEX idx_content_reports_resolved_by ON content_reports (resolved_by) WHERE resolved_by IS NOT NULL;

-- 관리자에게 신고 알림 (REPORT)
ALTER TABLE user_notifications DROP CONSTRAINT chk_user_notifications_kind;
ALTER TABLE user_notifications ADD CONSTRAINT chk_user_notifications_kind
    CHECK (kind IN ('THREAD_REPLY', 'MENTION', 'REPORT'));
-- 답글·멘션은 지금처럼 글 하나당 수신자에게 하나 (내 스레드 답글이 나를 멘션해도 THREAD_REPLY 하나),
-- 신고 알림은 그와 별개로 글 하나당 관리자에게 하나
ALTER TABLE user_notifications DROP CONSTRAINT uq_user_notifications_source;
CREATE UNIQUE INDEX uq_user_notifications_source ON user_notifications (recipient_id, thread_id, reply_id)
    NULLS NOT DISTINCT WHERE kind <> 'REPORT';
CREATE UNIQUE INDEX uq_user_notifications_report ON user_notifications (recipient_id, thread_id, reply_id)
    NULLS NOT DISTINCT WHERE kind = 'REPORT';
