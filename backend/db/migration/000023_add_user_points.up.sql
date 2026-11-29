-- 유저 포인트: 경험치(소모 불가, 레벨 산정)와 토큰(소모 가능)
ALTER TABLE users
    ADD COLUMN experience INTEGER NOT NULL DEFAULT 0 CHECK (experience >= 0),
    ADD COLUMN tokens INTEGER NOT NULL DEFAULT 0 CHECK (tokens >= 0);

-- 현재 유효한 포인트 지급 내역. (user_id, action, target_id)당 1행이며,
-- 액션 취소나 대상 콘텐츠 삭제 시 행을 지우고 잔액을 회수합니다.
CREATE TABLE user_point_ledger (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    action VARCHAR NOT NULL,
    target_id UUID NOT NULL,
    exp_delta INTEGER NOT NULL,
    token_delta INTEGER NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, action, target_id)
);

-- 작성자를 모르는 상태에서 대상 기준으로 회수할 때 사용 (콘텐츠 삭제)
CREATE INDEX idx_user_point_ledger_action_target ON user_point_ledger (action, target_id);
