package service

import (
	"context"

	"eventer-map-backend/internal/repository"

	"github.com/google/uuid"
)

// PointAction 은 포인트를 지급하는 유저 액션입니다. 별도 원장 없이 원본 행으로 지급 여부를 판정합니다.
//   - 작성(CREATE_*): 생성 시 지급. PENDING 상태에서 삭제(본인·관리자·투표)되거나, 스레드가 삭제되거나,
//     수정 리퀘스트가 거부(신뢰 투표 하한·작성자/관리자 삭제)되면 행의 author_id에서 회수합니다.
//     승인된 콘텐츠 삭제, 수정 리퀘스트 반영·만료·적용 불가는 회수하지 않습니다.
//   - 참가·평가·투표·추천: 원본 행이 새로 생기면 지급, 사용자가 취소하거나 작성자 수정으로 투표가 초기화돼
//     행이 사라지면 회수합니다.
//     대상 삭제로 CASCADE 삭제될 때는 회수하지 않습니다.
//
// 지급·회수는 users 행을 잠그므로 트랜잭션에서 이벤트·아티스트·공연장 행을 모두 변경한 뒤 마지막에 호출합니다.
// 순서가 뒤바뀌면 투표 초기화처럼 엔티티 → users 순으로 잠그는 트랜잭션과 데드락이 생깁니다.
//
// 회수량은 회수 시점의 pointRewards 이므로, 지급량을 바꾸면 이미 지급된 분과 회수량이 달라집니다.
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

// awardPoints 는 액션 1회분의 포인트를 지급합니다. 원본 행이 새로 생긴 경우에만 호출합니다.
func awardPoints(ctx context.Context, q repository.Querier, userID uuid.UUID, action PointAction) error {
	return q.AwardUserPoints(ctx, repository.AwardUserPointsParams{
		Amount: pointRewards[action],
		UserID: userID,
	})
}

// revokePoints 는 userIDs 항목마다 액션 1회분의 포인트를 회수합니다. 원본 행이 실제로 사라진 경우에만 호출합니다.
func revokePoints(ctx context.Context, q repository.Querier, action PointAction, userIDs ...uuid.UUID) error {
	if len(userIDs) == 0 {
		return nil
	}
	return q.RevokeUserPoints(ctx, repository.RevokeUserPointsParams{
		UserIds: userIDs,
		Amount:  pointRewards[action],
	})
}

// revokeAuthorPoints 는 삭제된 작성 콘텐츠의 작성자들에게서 작성 포인트를 회수합니다.
// 탈퇴로 author_id가 NULL이 된 콘텐츠는 건너뜁니다.
func revokeAuthorPoints(ctx context.Context, q repository.Querier, action PointAction, authorIDs ...uuid.NullUUID) error {
	ids := make([]uuid.UUID, 0, len(authorIDs))
	for _, a := range authorIDs {
		if a.Valid {
			ids = append(ids, a.UUID)
		}
	}
	return revokePoints(ctx, q, action, ids...)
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
