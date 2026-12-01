-- 저신뢰 자동 삭제된 이벤트의 평점이 공연장/출연자 평점에 남아 있던 문제를 바로잡기 위해
-- 현재 존재하는 이벤트 기준으로 평점을 다시 동기화합니다. (RecalculateXxxRatingFromEvents 와 동일한 식)
UPDATE venues v
SET
    rating_sum = COALESCE((
        SELECT SUM(e.rating_sum / e.rating_count)
        FROM events e
        WHERE e.venue_id = v.id AND e.rating_count > 0
    ), 0),
    rating_count = COALESCE((
        SELECT COUNT(*)::int
        FROM events e
        WHERE e.venue_id = v.id AND e.rating_count > 0
    ), 0);

UPDATE artists a
SET
    rating_sum = COALESCE((
        SELECT SUM(e.rating_sum / e.rating_count)
        FROM event_artists ea
        JOIN events e ON ea.event_id = e.id
        WHERE ea.artist_id = a.id AND e.rating_count > 0
    ), 0),
    rating_count = COALESCE((
        SELECT COUNT(*)::int
        FROM event_artists ea
        JOIN events e ON ea.event_id = e.id
        WHERE ea.artist_id = a.id AND e.rating_count > 0
    ), 0);
