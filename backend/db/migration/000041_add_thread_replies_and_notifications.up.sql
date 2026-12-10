-- 스레드 답글 (깊이 1단: 스레드 → 답글)
CREATE TABLE event_thread_replies (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    thread_id UUID NOT NULL REFERENCES event_threads(id) ON DELETE CASCADE,
    author_id UUID REFERENCES users(id) ON DELETE SET NULL,
    content TEXT NOT NULL CONSTRAINT chk_event_thread_replies_content_length
        CHECK (char_length(content) BETWEEN 1 AND 1000),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 스레드별 오래된 순 커서 페이지네이션 + replyCount 집계
CREATE INDEX idx_event_thread_replies_thread ON event_thread_replies (thread_id, created_at, id);
-- 탈퇴 시 SET NULL 가속 + 봇 24시간 답글 수 집계
CREATE INDEX idx_event_thread_replies_author ON event_thread_replies (author_id, created_at);

-- 답글·멘션 알림. 글 하나당 수신자 한 명에게 알림 하나 (reply_id NULL = 스레드 본문 멘션)
CREATE TABLE user_notifications (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    recipient_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind VARCHAR NOT NULL CONSTRAINT chk_user_notifications_kind
        CHECK (kind IN ('THREAD_REPLY', 'MENTION')),
    actor_id UUID REFERENCES users(id) ON DELETE SET NULL,
    thread_id UUID NOT NULL REFERENCES event_threads(id) ON DELETE CASCADE,
    reply_id UUID REFERENCES event_thread_replies(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    read_at TIMESTAMPTZ,
    CONSTRAINT uq_user_notifications_source UNIQUE NULLS NOT DISTINCT (recipient_id, thread_id, reply_id)
);

CREATE INDEX idx_user_notifications_recipient ON user_notifications (recipient_id, created_at DESC, id DESC);
CREATE INDEX idx_user_notifications_unread ON user_notifications (recipient_id) WHERE read_at IS NULL;
-- 탈퇴 시 actor_id SET NULL 가속, 답글 삭제 CASCADE 가속
CREATE INDEX idx_user_notifications_actor ON user_notifications (actor_id);
CREATE INDEX idx_user_notifications_reply ON user_notifications (reply_id) WHERE reply_id IS NOT NULL;
CREATE INDEX idx_user_notifications_thread ON user_notifications (thread_id);
