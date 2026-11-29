package service

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"math"
	"strings"
	"testing"
	"time"

	"eventer-map-backend/internal/repository"

	"github.com/google/uuid"
)

func TestLevelForExperience(t *testing.T) {
	cases := []struct {
		exp  int32
		want int32
	}{
		{0, 1}, {49, 1}, {50, 2}, {149, 2}, {150, 3}, {499, 4}, {500, 5}, {2249, 9}, {2250, 10},
	}
	for _, c := range cases {
		if got := LevelForExperience(c.exp); got != c.want {
			t.Errorf("LevelForExperience(%d) = %d, want %d", c.exp, got, c.want)
		}
	}

	// Must terminate without int32 overflow at the top of the range.
	top := LevelForExperience(math.MaxInt32)
	if ExperienceForLevel(top) > math.MaxInt32 || ExperienceForLevel(top+1) <= math.MaxInt32 {
		t.Fatalf("level %d is not the correct bound for MaxInt32", top)
	}
}

func TestEveryPointActionHasReward(t *testing.T) {
	for _, a := range []PointAction{
		PointCreateEvent, PointCreateArtist, PointCreateVenue, PointCreateModificationRequest,
		PointCreateThread, PointAttendEvent, PointRateEvent, PointVoteModificationRequest,
		PointVoteCredit, PointRecommendThread,
	} {
		if pointRewards[a] <= 0 {
			t.Errorf("action %s has no positive reward", a)
		}
	}
}

type pointCall struct {
	op     string // award | revoke
	action string
	userID driver.Value
	amount driver.Value
}

// pointRecorder captures AwardUserPoints / RevokeUserPoints executions issued through the stub DB.
func pointRecorder(calls *[]pointCall) func(string, []driver.NamedValue) {
	return func(query string, args []driver.NamedValue) {
		switch {
		case strings.Contains(query, "name: AwardUserPoints"):
			*calls = append(*calls, pointCall{op: "award", userID: args[0].Value, action: args[1].Value.(string), amount: args[3].Value})
		case strings.Contains(query, "name: RevokeUserPoints"):
			*calls = append(*calls, pointCall{op: "revoke", action: args[0].Value.(string), userID: args[2].Value})
		}
	}
}

func threadStubRows(threadID, eventID, authorID uuid.UUID) driver.Rows {
	now := time.Now().UTC()
	return &stubRows{
		cols: []string{"id", "event_id", "author_id", "content", "recommend_count", "created_at", "updated_at"},
		data: [][]driver.Value{{threadID.String(), eventID.String(), authorID.String(), "hi", int64(0), now, now}},
	}
}

func newPointStubDB(calls *[]pointCall, state *stubTxState, queryFn func(string, []driver.NamedValue) (driver.Rows, error)) *sql.DB {
	return sql.OpenDB(&stubConnector{state: state, execFn: pointRecorder(calls), queryFn: queryFn})
}

func expectSinglePointCall(t *testing.T, calls []pointCall, want pointCall) {
	t.Helper()
	if len(calls) != 1 {
		t.Fatalf("expected exactly one point call, got %+v", calls)
	}
	got := calls[0]
	if got.op != want.op || got.action != want.action || got.userID != want.userID {
		t.Fatalf("point call = %+v, want %+v", got, want)
	}
	if want.amount != nil && got.amount != want.amount {
		t.Fatalf("point amount = %v, want %v", got.amount, want.amount)
	}
}

func TestThreadRecommendationPoints(t *testing.T) {
	userID, authorID, threadID, eventID := uuid.New(), uuid.New(), uuid.New(), uuid.New()

	queryFn := func(query string, _ []driver.NamedValue) (driver.Rows, error) {
		switch {
		case strings.Contains(query, "name: GetUserByID"):
			return userStubRows(repository.User{ID: userID, Role: "USER"}), nil
		case strings.Contains(query, "name: GetEventThread :one"):
			return threadStubRows(threadID, eventID, authorID), nil
		case strings.Contains(query, "name: AddThreadRecommendCount"):
			return &stubRows{cols: []string{"recommend_count"}, data: [][]driver.Value{{int64(1)}}}, nil
		}
		return &stubRows{}, nil
	}

	t.Run("recommend awards RECOMMEND_THREAD inside the transaction", func(t *testing.T) {
		var calls []pointCall
		state := &stubTxState{}
		db := newPointStubDB(&calls, state, queryFn)
		svc := NewThreadService(repository.New(db), db)

		if _, err := svc.SetRecommendation(context.Background(), threadID, userID, true); err != nil {
			t.Fatalf("SetRecommendation: %v", err)
		}
		expectSinglePointCall(t, calls, pointCall{op: "award", action: string(PointRecommendThread), userID: userID.String(), amount: int64(pointRewards[PointRecommendThread])})
		if state.committed != 1 {
			t.Fatalf("expected one committed tx, got %+v", state)
		}
	})

	t.Run("unrecommend revokes the viewer's RECOMMEND_THREAD points", func(t *testing.T) {
		var calls []pointCall
		db := newPointStubDB(&calls, nil, queryFn)
		svc := NewThreadService(repository.New(db), db)

		if _, err := svc.SetRecommendation(context.Background(), threadID, userID, false); err != nil {
			t.Fatalf("SetRecommendation: %v", err)
		}
		expectSinglePointCall(t, calls, pointCall{op: "revoke", action: string(PointRecommendThread), userID: userID.String()})
	})

	t.Run("banned user cannot recommend and earns nothing", func(t *testing.T) {
		var calls []pointCall
		db := newPointStubDB(&calls, nil, func(query string, args []driver.NamedValue) (driver.Rows, error) {
			if strings.Contains(query, "name: GetUserByID") {
				return userStubRows(repository.User{ID: userID, Role: "USER", IsBanned: true}), nil
			}
			return queryFn(query, args)
		})
		svc := NewThreadService(repository.New(db), db)

		if _, err := svc.SetRecommendation(context.Background(), threadID, userID, true); err != ErrUserBanned {
			t.Fatalf("expected ErrUserBanned, got %v", err)
		}
		if len(calls) != 0 {
			t.Fatalf("banned user must not earn points, got %+v", calls)
		}
	})
}

func TestDeleteThreadRevokesAuthorPoints(t *testing.T) {
	authorID, threadID, eventID := uuid.New(), uuid.New(), uuid.New()
	var calls []pointCall
	db := newPointStubDB(&calls, nil, func(query string, _ []driver.NamedValue) (driver.Rows, error) {
		if strings.Contains(query, "name: GetEventThread :one") {
			return threadStubRows(threadID, eventID, authorID), nil
		}
		return &stubRows{}, nil
	})
	svc := NewThreadService(repository.New(db), db)

	if err := svc.DeleteThread(context.Background(), threadID, authorID); err != nil {
		t.Fatalf("DeleteThread: %v", err)
	}
	// Revocation is by target (user_id NULL) so it applies regardless of who deletes.
	expectSinglePointCall(t, calls, pointCall{op: "revoke", action: string(PointCreateThread), userID: nil})
}

func TestPutEventActionAttendPoints(t *testing.T) {
	userID, eventID := uuid.New(), uuid.New()

	cases := []struct {
		name   string
		status int32
		want   pointCall
	}{
		{"attending awards ATTEND_EVENT", 2, pointCall{op: "award", action: string(PointAttendEvent), userID: userID.String(), amount: int64(pointRewards[PointAttendEvent])}},
		{"clearing attendance revokes ATTEND_EVENT", 0, pointCall{op: "revoke", action: string(PointAttendEvent), userID: userID.String()}},
		{"switching to interested revokes ATTEND_EVENT", 1, pointCall{op: "revoke", action: string(PointAttendEvent), userID: userID.String()}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var calls []pointCall
			// No existing rating (empty rows → sql.ErrNoRows), so only the attendance points move.
			db := newPointStubDB(&calls, nil, nil)
			svc := NewEventService(repository.New(db), db)

			if err := svc.PutEventAction(context.Background(), userID, eventID, c.status); err != nil {
				t.Fatalf("PutEventAction: %v", err)
			}
			expectSinglePointCall(t, calls, c.want)
		})
	}
}
