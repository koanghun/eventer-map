package service

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"eventer-map-backend/internal/repository"
	"eventer-map-backend/internal/store"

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
	op     string       // award | revoke
	users  driver.Value // award: user id; revoke: postgres uuid array literal
	amount driver.Value
}

func awardCall(action PointAction, userID uuid.UUID) pointCall {
	return pointCall{op: "award", users: userID.String(), amount: int64(pointRewards[action])}
}

func revokeCall(action PointAction, userIDs ...uuid.UUID) pointCall {
	ids := make([]string, len(userIDs))
	for i, id := range userIDs {
		ids[i] = `"` + id.String() + `"`
	}
	return pointCall{op: "revoke", users: "{" + strings.Join(ids, ",") + "}", amount: int64(pointRewards[action])}
}

// pointRecorder captures AwardUserPoints / RevokeUserPoints executions issued through the stub DB.
func pointRecorder(calls *[]pointCall) func(string, []driver.NamedValue) {
	return func(query string, args []driver.NamedValue) {
		switch {
		case strings.Contains(query, "name: AwardUserPoints"):
			*calls = append(*calls, pointCall{op: "award", amount: args[0].Value, users: args[1].Value})
		case strings.Contains(query, "name: RevokeUserPoints"):
			*calls = append(*calls, pointCall{op: "revoke", amount: args[0].Value, users: args[1].Value})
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

// humanUserRows answers the attendance path's user lookup with a regular (non-bot) user.
func humanUserRows(query string, _ []driver.NamedValue) (driver.Rows, error) {
	if strings.Contains(query, "name: GetUserByID") {
		return userStubRows(repository.User{ID: uuid.New()}), nil
	}
	return &stubRows{}, nil
}

func newPointStubDB(calls *[]pointCall, state *stubTxState, queryFn func(string, []driver.NamedValue) (driver.Rows, error)) *sql.DB {
	return sql.OpenDB(&stubConnector{state: state, execFn: pointRecorder(calls), queryFn: queryFn})
}

func expectSinglePointCall(t *testing.T, calls []pointCall, want pointCall) {
	t.Helper()
	if len(calls) != 1 {
		t.Fatalf("expected exactly one point call, got %+v", calls)
	}
	if calls[0] != want {
		t.Fatalf("point call = %+v, want %+v", calls[0], want)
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
		svc := NewThreadService(store.New(db))

		if _, err := svc.SetRecommendation(context.Background(), threadID, userID, true); err != nil {
			t.Fatalf("SetRecommendation: %v", err)
		}
		expectSinglePointCall(t, calls, awardCall(PointRecommendThread, userID))
		if state.committed != 1 {
			t.Fatalf("expected one committed tx, got %+v", state)
		}
	})

	t.Run("unrecommend revokes the viewer's RECOMMEND_THREAD points", func(t *testing.T) {
		var calls []pointCall
		db := newPointStubDB(&calls, nil, queryFn)
		svc := NewThreadService(store.New(db))

		if _, err := svc.SetRecommendation(context.Background(), threadID, userID, false); err != nil {
			t.Fatalf("SetRecommendation: %v", err)
		}
		expectSinglePointCall(t, calls, revokeCall(PointRecommendThread, userID))
	})

	t.Run("banned user cannot recommend and earns nothing", func(t *testing.T) {
		var calls []pointCall
		db := newPointStubDB(&calls, nil, func(query string, args []driver.NamedValue) (driver.Rows, error) {
			if strings.Contains(query, "name: GetUserByID") {
				return userStubRows(repository.User{ID: userID, Role: "USER", IsBanned: true}), nil
			}
			return queryFn(query, args)
		})
		svc := NewThreadService(store.New(db))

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
	svc := NewThreadService(store.New(db))

	if err := svc.DeleteThread(context.Background(), threadID, authorID); err != nil {
		t.Fatalf("DeleteThread: %v", err)
	}
	expectSinglePointCall(t, calls, revokeCall(PointCreateThread, authorID))
}

func TestPutEventActionAttendPoints(t *testing.T) {
	userID, eventID := uuid.New(), uuid.New()

	cases := []struct {
		name   string
		status int32
		want   pointCall
	}{
		{"attending awards ATTEND_EVENT", 2, awardCall(PointAttendEvent, userID)},
		{"clearing attendance revokes ATTEND_EVENT", 0, revokeCall(PointAttendEvent, userID)},
		{"switching to interested revokes ATTEND_EVENT", 1, revokeCall(PointAttendEvent, userID)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var calls []pointCall
			// No existing rating (empty rows → sql.ErrNoRows), so only the attendance points move.
			db := newPointStubDB(&calls, nil, humanUserRows)
			svc := NewEventService(store.New(db))

			if err := svc.PutEventAction(context.Background(), userID, eventID, c.status); err != nil {
				t.Fatalf("PutEventAction: %v", err)
			}
			expectSinglePointCall(t, calls, c.want)
		})
	}
}

func TestPutEventActionAlreadyAttendingAwardsNothing(t *testing.T) {
	var calls []pointCall
	db := sql.OpenDB(&stubConnector{
		execFn:  pointRecorder(&calls),
		queryFn: humanUserRows,
		rowsAffectedFn: func(query string) int64 {
			if strings.Contains(query, "name: AttendEvent") {
				return 0 // already attending: no state change
			}
			return 1
		},
	})
	svc := NewEventService(store.New(db))

	if err := svc.PutEventAction(context.Background(), uuid.New(), uuid.New(), 2); err != nil {
		t.Fatalf("PutEventAction: %v", err)
	}
	if len(calls) != 0 {
		t.Fatalf("re-attending must not award points again, got %+v", calls)
	}
}

func artistCreditStubRows(id uuid.UUID, status string) driver.Rows {
	return &stubRows{
		cols: []string{"id", "status", "credit_score", "credit_count", "high_credit_since", "low_credit_since"},
		data: [][]driver.Value{{id.String(), status, int64(1), int64(1), nil, nil}},
	}
}

func TestArtistCreditVotePoints(t *testing.T) {
	voterID, authorID, artistID := uuid.New(), uuid.New(), uuid.New()

	cases := []struct {
		name           string
		artistStatus   string
		afterRecalc    string
		score          int32
		inserted       bool
		deletedRows    int64
		wantErr        error
		want           []pointCall
		wantRolledBack bool
	}{
		{name: "new vote on a pending artist awards VOTE_CREDIT", artistStatus: "PENDING", afterRecalc: "PENDING", score: 1, inserted: true, want: []pointCall{awardCall(PointVoteCredit, voterID)}},
		{name: "changing an existing vote awards nothing", artistStatus: "PENDING", afterRecalc: "PENDING", score: -1, inserted: false},
		{name: "cancelling a vote revokes VOTE_CREDIT", artistStatus: "PENDING", afterRecalc: "PENDING", score: 0, deletedRows: 1, want: []pointCall{revokeCall(PointVoteCredit, voterID)}},
		{name: "cancelling without a vote revokes nothing", artistStatus: "PENDING", afterRecalc: "PENDING", score: 0, deletedRows: 0},
		{name: "approved artist rejects votes", artistStatus: "APPROVED", score: 1, inserted: true, wantErr: ErrCreditVoteClosed},
		{name: "artist approved before the vote locks it rolls back", artistStatus: "PENDING", afterRecalc: "APPROVED", score: 1, inserted: true, wantErr: ErrCreditVoteClosed, want: []pointCall{}, wantRolledBack: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var calls []pointCall
			state := &stubTxState{}
			db := sql.OpenDB(&stubConnector{
				state:  state,
				execFn: pointRecorder(&calls),
				rowsAffectedFn: func(query string) int64 {
					if strings.Contains(query, "name: DeleteArtistCreditVote") {
						return c.deletedRows
					}
					return 1
				},
				queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
					switch {
					case strings.Contains(query, "name: GetUserByID"):
						return userStubRows(repository.User{ID: voterID, Role: "USER"}), nil
					case strings.Contains(query, "name: GetArtist :one"), strings.Contains(query, "name: GetArtistForUpdate"):
						return artistStubRows(repository.Artist{ID: artistID, OfficialName: "A", Gender: "UNKNOWN", Status: c.artistStatus, AuthorID: uuid.NullUUID{UUID: authorID, Valid: true}}), nil
					case strings.Contains(query, "name: UpsertArtistCreditVote"):
						return &stubRows{cols: []string{"inserted"}, data: [][]driver.Value{{c.inserted}}}, nil
					case strings.Contains(query, "name: RecalculateArtistCredit"):
						return artistCreditStubRows(artistID, c.afterRecalc), nil
					}
					return &stubRows{}, nil
				},
			})
			svc := NewCreditService(store.New(db), nil)
			svc.lastLifecycleRun.Store(time.Now().UnixNano())

			_, err := svc.VoteEntityCredit(context.Background(), "ARTIST", artistID, voterID, c.score)
			if !errors.Is(err, c.wantErr) {
				t.Fatalf("err = %v, want %v", err, c.wantErr)
			}
			if c.wantRolledBack {
				if state.rolledBack != 1 || state.committed != 0 {
					t.Fatalf("expected rollback, got %+v", state)
				}
				return // points executed inside a rolled-back tx do not persist
			}
			if len(calls) != len(c.want) {
				t.Fatalf("point calls = %+v, want %+v", calls, c.want)
			}
			for i := range c.want {
				if calls[i] != c.want[i] {
					t.Fatalf("point call = %+v, want %+v", calls[i], c.want[i])
				}
			}
		})
	}
}

func TestDeleteArtistRevokesOnlyPendingAuthorPoints(t *testing.T) {
	adminID, authorID, artistID := uuid.New(), uuid.New(), uuid.New()

	for _, status := range []string{"PENDING", "APPROVED"} {
		t.Run(status, func(t *testing.T) {
			var calls []pointCall
			db := newPointStubDB(&calls, nil, func(query string, _ []driver.NamedValue) (driver.Rows, error) {
				switch {
				case strings.Contains(query, "name: GetUserByID"):
					return userStubRows(repository.User{ID: adminID, Role: "ADMIN"}), nil
				case strings.Contains(query, "name: GetArtist :one"):
					return artistStubRows(repository.Artist{ID: artistID, OfficialName: "A", Gender: "UNKNOWN", Status: status, AuthorID: uuid.NullUUID{UUID: authorID, Valid: true}}), nil
				case strings.Contains(query, "name: CheckArtistInEvent"):
					return &stubRows{cols: []string{"exists"}, data: [][]driver.Value{{false}}}, nil
				case strings.Contains(query, "name: DeleteArtist :one"):
					return &stubRows{cols: []string{"status", "author_id"}, data: [][]driver.Value{{status, authorID.String()}}}, nil
				}
				return &stubRows{}, nil
			})
			svc := NewArtistService(store.New(db), nil)

			if err := svc.DeleteArtist(context.Background(), artistID, adminID); err != nil {
				t.Fatalf("DeleteArtist: %v", err)
			}
			if status == "PENDING" {
				expectSinglePointCall(t, calls, revokeCall(PointCreateArtist, authorID))
			} else if len(calls) != 0 {
				t.Fatalf("approved artist deletion must not revoke points, got %+v", calls)
			}
		})
	}
}

func TestPutEventActionSerializesBeforeReadingAttendance(t *testing.T) {
	for _, status := range []int32{0, 1, 2} {
		t.Run(fmt.Sprintf("status %d", status), func(t *testing.T) {
			var execs []string
			db := sql.OpenDB(&stubConnector{queryFn: humanUserRows, execFn: func(query string, _ []driver.NamedValue) {
				for _, name := range []string{"LockUserEventAction", "AttendEvent", "LeaveEventAttendance"} {
					if strings.Contains(query, "name: "+name+" ") {
						execs = append(execs, name)
					}
				}
			}})
			if err := NewEventService(store.New(db)).PutEventAction(context.Background(), uuid.New(), uuid.New(), status); err != nil {
				t.Fatalf("PutEventAction: %v", err)
			}
			if len(execs) < 2 || execs[0] != "LockUserEventAction" {
				t.Fatalf("the (user, event) lock must come before the attendance transition, got %v", execs)
			}
		})
	}
}

func TestPutEventActionNotAttendingRevokesNothing(t *testing.T) {
	var calls []pointCall
	db := sql.OpenDB(&stubConnector{
		execFn: pointRecorder(&calls),
		rowsAffectedFn: func(query string) int64 {
			if strings.Contains(query, "name: LeaveEventAttendance") {
				return 0 // was only bookmarked (or had no row)
			}
			return 1
		},
	})
	if err := NewEventService(store.New(db)).PutEventAction(context.Background(), uuid.New(), uuid.New(), 0); err != nil {
		t.Fatalf("PutEventAction: %v", err)
	}
	if len(calls) != 0 {
		t.Fatalf("leaving without attending must not revoke, got %+v", calls)
	}
}

func TestRateEventAwardsOnlyFirstRating(t *testing.T) {
	userID, eventID := uuid.New(), uuid.New()
	for _, inserted := range []bool{true, false} {
		t.Run(fmt.Sprintf("inserted=%v", inserted), func(t *testing.T) {
			var calls []pointCall
			db := newPointStubDB(&calls, nil, func(query string, _ []driver.NamedValue) (driver.Rows, error) {
				switch {
				case strings.Contains(query, "name: GetUserByID"):
					return userStubRows(repository.User{ID: userID}), nil
				case strings.Contains(query, "name: GetEventForUpdate"):
					return eventStubRows(eventID, time.Now().Add(-time.Hour), "APPROVED"), nil
				case strings.Contains(query, "name: GetUserEventAction"):
					return &stubRows{cols: []string{"status"}, data: [][]driver.Value{{int64(2)}}}, nil
				case strings.Contains(query, "name: RateEvent"):
					return &stubRows{cols: []string{"inserted"}, data: [][]driver.Value{{inserted}}}, nil
				}
				return &stubRows{}, nil
			})
			if err := NewEventService(store.New(db)).RateEvent(context.Background(), eventID, userID, 4); err != nil {
				t.Fatalf("RateEvent: %v", err)
			}
			if inserted {
				expectSinglePointCall(t, calls, awardCall(PointRateEvent, userID))
			} else if len(calls) != 0 {
				t.Fatalf("changing a rating must not award again, got %+v", calls)
			}
		})
	}
}

func TestDeleteEventRevokesOnlyPendingAuthorPoints(t *testing.T) {
	adminID, authorID, eventID := uuid.New(), uuid.New(), uuid.New()
	for _, status := range []string{"PENDING", "APPROVED"} {
		t.Run(status, func(t *testing.T) {
			var calls []pointCall
			db := newPointStubDB(&calls, nil, func(query string, _ []driver.NamedValue) (driver.Rows, error) {
				switch {
				case strings.Contains(query, "name: GetUserByID"):
					return userStubRows(repository.User{ID: adminID, Role: "ADMIN"}), nil
				case strings.Contains(query, "name: GetEvent :one"):
					return eventStubRows(eventID, time.Now().Add(time.Hour), status), nil
				case strings.Contains(query, "name: DeleteEvent :one"):
					return &stubRows{cols: []string{"status", "author_id"}, data: [][]driver.Value{{status, authorID.String()}}}, nil
				}
				return &stubRows{}, nil
			})
			if err := NewEventService(store.New(db)).DeleteEvent(context.Background(), eventID, adminID); err != nil {
				t.Fatalf("DeleteEvent: %v", err)
			}
			if status == "PENDING" {
				expectSinglePointCall(t, calls, revokeCall(PointCreateEvent, authorID))
			} else if len(calls) != 0 {
				t.Fatalf("approved event deletion must not revoke points, got %+v", calls)
			}
		})
	}
}

func TestDeleteModificationRequestRevokesOnce(t *testing.T) {
	adminID, authorID := uuid.New(), uuid.New()
	req := repository.ModificationRequest{
		ID: uuid.New(), EntityType: "VENUE", EntityID: uuid.New(),
		AuthorID:     uuid.NullUUID{UUID: authorID, Valid: true},
		ProposedData: []byte(`{"officialName":"X"}`), Status: "PENDING",
	}
	for _, deleted := range []int64{1, 0} {
		t.Run(fmt.Sprintf("deleted=%d", deleted), func(t *testing.T) {
			var calls []pointCall
			db := sql.OpenDB(&stubConnector{
				execFn: pointRecorder(&calls),
				rowsAffectedFn: func(query string) int64 {
					if strings.Contains(query, "name: DeleteModificationRequest ") {
						return deleted // 0: a concurrent request already removed it
					}
					return 1
				},
				queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
					switch {
					case strings.Contains(query, "name: GetUserByID"):
						return userStubRows(repository.User{ID: adminID, Role: "ADMIN"}), nil
					case strings.Contains(query, "name: GetModificationRequest :one"):
						return modificationRequestStubRows(req, true), nil
					}
					return &stubRows{}, nil
				},
			})
			if err := NewCreditService(store.New(db), nil).DeleteModificationRequest(context.Background(), req.ID, adminID); err != nil {
				t.Fatalf("DeleteModificationRequest: %v", err)
			}
			if deleted == 1 {
				expectSinglePointCall(t, calls, revokeCall(PointCreateModificationRequest, authorID))
			} else if len(calls) != 0 {
				t.Fatalf("a request deleted by someone else must not be revoked twice, got %+v", calls)
			}
		})
	}
}
