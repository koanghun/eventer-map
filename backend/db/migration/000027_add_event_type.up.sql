-- 이벤트 종류: SINGLE(라이브 등 단일 이벤트), PERIOD(전시회·팝업 스토어 등 기간 이벤트)
-- PERIOD는 start_time = 시작일 + 개점 시각, end_time = 종료일 + 폐점 시각(JST)으로 저장합니다.
ALTER TABLE events
    ADD COLUMN event_type VARCHAR NOT NULL DEFAULT 'SINGLE'
        CONSTRAINT events_event_type_check CHECK (event_type IN ('SINGLE', 'PERIOD'));
