-- 이벤트 카테고리(장르). 이벤트당 하나이며, 기존 이벤트는 OTHER(기타)로 채웁니다.
ALTER TABLE events
    ADD COLUMN category VARCHAR NOT NULL DEFAULT 'OTHER'
        CONSTRAINT events_category_check CHECK (category IN (
            'LIVE', 'EXHIBITION', 'POPUP_STORE', 'FAN_MEETING', 'TALK_SHOW',
            'FESTIVAL', 'READING', 'MUSICAL', 'PLAY', 'OTHER'
        ));

-- 카테고리 필터 + 기간(end_time >= 검색 시작일) 조회용
CREATE INDEX IF NOT EXISTS idx_events_category_end_time
ON events (category, end_time);
