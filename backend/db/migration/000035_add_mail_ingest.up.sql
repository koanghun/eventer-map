-- 메일 기반 자동 수집(#22): 수신 메일 처리 기록, 출처 공연 ID ↔ 이벤트 연결, 출연자 이름 정규화, 수집용 봇 계정.

-- 메일 원문은 저장하지 않는다(수신자 개인정보 포함, 원본은 Gmail에 남음).
CREATE TABLE inbound_emails (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    message_id VARCHAR NOT NULL UNIQUE,
    source VARCHAR, -- 출처 설정 ID. 등록되지 않은 발신자면 NULL
    from_address VARCHAR NOT NULL,
    received_at TIMESTAMPTZ NOT NULL,
    -- RECEIVED: 처리 중(중단되면 FAILED와 함께 재처리 대상)
    status VARCHAR NOT NULL DEFAULT 'RECEIVED'
        CONSTRAINT inbound_emails_status_check CHECK (status IN (
            'RECEIVED', 'PROCESSED', 'SKIPPED_DUPLICATE', 'NEEDS_REVIEW', 'FAILED', 'UNSUPPORTED_SOURCE'
        )),
    attempts INTEGER NOT NULL DEFAULT 1 CHECK (attempts >= 1), -- 처리 시도 횟수(재처리 상한 판정)
    items_total INTEGER NOT NULL DEFAULT 0 CHECK (items_total >= 0),
    items_created INTEGER NOT NULL DEFAULT 0 CHECK (items_created >= 0),
    -- AI 사용량은 호출 직후마다 누적한다(재시도·중단된 실행 포함). 일일 상한은 ingest_ai_daily_usage로 판정한다.
    ai_calls INTEGER NOT NULL DEFAULT 0 CHECK (ai_calls >= 0),
    ai_input_tokens INTEGER NOT NULL DEFAULT 0 CHECK (ai_input_tokens >= 0),
    ai_output_tokens INTEGER NOT NULL DEFAULT 0 CHECK (ai_output_tokens >= 0),
    review_payload JSONB NOT NULL DEFAULT '[]'::jsonb, -- NEEDS_REVIEW 항목의 추출 실패 단락 목록(수신자 정보 제외)
    error TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 일일 AI 사용량(상한 판정용). 호출이 실제로 일어난 날짜(애플리케이션 기준 시간대)에 누적한다.
CREATE TABLE ingest_ai_daily_usage (
    usage_date DATE PRIMARY KEY,
    calls INTEGER NOT NULL DEFAULT 0 CHECK (calls >= 0),
    input_tokens BIGINT NOT NULL DEFAULT 0 CHECK (input_tokens >= 0),
    output_tokens BIGINT NOT NULL DEFAULT 0 CHECK (output_tokens >= 0),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 출처 공연 ID는 내부 중복 판정 전용(API 비노출).
-- 이벤트가 투표로 삭제돼도 행은 남겨(event_id NULL) 같은 공연을 다시 만들지 않는다.
CREATE TABLE event_source_refs (
    source VARCHAR NOT NULL,
    external_id VARCHAR NOT NULL,
    event_id UUID REFERENCES events(id) ON DELETE SET NULL,
    inbound_email_id UUID REFERENCES inbound_emails(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (source, external_id)
);

CREATE INDEX idx_event_source_refs_event_id ON event_source_refs (event_id);

-- 공연장(000022)과 같은 정규화(NFKC + 소문자 + 공백 제거)로 출연자 이름을 매칭한다.
ALTER TABLE artists
    ADD COLUMN normalized_name TEXT NOT NULL
    GENERATED ALWAYS AS (
        regexp_replace(LOWER(normalize(official_name, NFKC)), '[[:space:]]+', '', 'g')
    ) STORED;

CREATE INDEX idx_artists_normalized_name
    ON artists (normalized_name)
    WHERE status != 'REJECTED';

-- 자동 수집 봇: 비밀번호·이메일·소셜 연동이 없어 로그인할 수 없다. role=USER라 PENDING으로만 생성한다.
-- ID는 backend 코드의 상수와 일치해야 한다.
INSERT INTO users (id, display_name, role)
VALUES ('00000000-0000-4000-8000-000000000b07', 'Eventer Bot', 'USER');
