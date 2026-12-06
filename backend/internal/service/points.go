package service

import (
	"context"

	"eventer-map-backend/internal/repository"

	"github.com/google/uuid"
)

// PointAction 은 포인트 지급 원장(user_point_ledger)의 action 값입니다.
type PointAction string

const (
	PointCreateEvent               PointAction = "CREATE_EVENT"
	PointCreateArtist              PointAction = "CREATE_ARTIST"
	PointCreateVenue               PointAction = "CREATE_VENUE"
	PointCreateModificationRequest PointAction = "CREATE_MODIFICATION_REQUEST"
	PointCreateThread              PointAction = "CREATE_THREAD"
	PointAttendEvent               PointAction = "ATTEND_EVENT"
	PointRateEvent                 PointAction = "RATE_EVENT"
	PointVoteModificationRequest   PointAction = "VOTE_MODIFICATION_REQUEST"
	PointVoteCredit                PointAction = "VOTE_CREDIT"
	PointRecommendThread           PointAction = "RECOMMEND_THREAD"
)

// pointRewards 는 액션별 지급량입니다. 경험치와 토큰을 같은 양만큼 지급합니다.
var pointRewards = map[PointAction]int32{
	PointCreateEvent:               30,
	PointCreateArtist:              20,
	PointCreateVenue:               20,
	PointCreateModificationRequest: 10,
	PointCreateThread:              5,
	PointAttendEvent:               5,
	PointRateEvent:                 3,
	PointVoteModificationRequest:   2,
	PointVoteCredit:                2,
	PointRecommendThread:           1,
}

// awardPoints 는 (user, action, target)당 한 번만 포인트를 지급합니다.
func awardPoints(ctx context.Context, q repository.Querier, userID uuid.UUID, action PointAction, targetID uuid.UUID) error {
	if userID == BotUserID {
		return nil
	}
	amount := pointRewards[action]
	_, err := q.AwardUserPoints(ctx, repository.AwardUserPointsParams{
		UserID:     userID,
		Action:     string(action),
		TargetID:   targetID,
		ExpDelta:   amount,
		TokenDelta: amount,
	})
	return err
}

// revokeUserPoints 는 특정 유저가 대상에 대해 받은 포인트를 회수합니다 (액션 취소).
func revokeUserPoints(ctx context.Context, q repository.Querier, userID uuid.UUID, action PointAction, targetID uuid.UUID) error {
	_, err := q.RevokeUserPoints(ctx, repository.RevokeUserPointsParams{
		Action:    string(action),
		TargetIds: []uuid.UUID{targetID},
		UserID:    uuid.NullUUID{UUID: userID, Valid: true},
	})
	return err
}

// revokeTargetPoints 는 대상(콘텐츠) 삭제 시 해당 대상으로 지급된 포인트를 모두 회수합니다.
func revokeTargetPoints(ctx context.Context, q repository.Querier, action PointAction, targetIDs ...uuid.UUID) error {
	if len(targetIDs) == 0 {
		return nil
	}
	_, err := q.RevokeUserPoints(ctx, repository.RevokeUserPointsParams{
		Action:    string(action),
		TargetIds: targetIDs,
	})
	return err
}

// LevelExperienceStep 기준으로 레벨 L 도달에 필요한 누적 경험치는 Step·L·(L−1) 입니다.
// (Lv2=50, Lv5=500, Lv10=2250)
const LevelExperienceStep int64 = 25

// ExperienceForLevel 은 레벨 도달에 필요한 누적 경험치를 반환합니다.
func ExperienceForLevel(level int32) int64 {
	if level <= 1 {
		return 0
	}
	l := int64(level)
	return LevelExperienceStep * l * (l - 1)
}

// LevelForExperience 는 누적 경험치로 레벨을 산정합니다 (최소 1).
func LevelForExperience(experience int32) int32 {
	level := int32(1)
	for int64(experience) >= ExperienceForLevel(level+1) {
		level++
	}
	return level
}
