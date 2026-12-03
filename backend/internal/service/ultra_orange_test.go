package service

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"strings"
	"testing"
	"time"

	"eventer-map-backend/internal/repository"

	"github.com/google/uuid"
)

func eventStubRows(id uuid.UUID, endTime time.Time, status string) driver.Rows {
	return typedEventStubRows(id, EventTypeSingle, endTime.Add(-2*time.Hour), endTime, status)
}

func typedEventStubRows(id uuid.UUID, eventType string, startTime, endTime time.Time, status string) driver.Rows {
	now := time.Now().UTC()
	return &stubRows{
		cols: []string{
			"id", "title", "venue_id", "opening_time", "start_time", "end_time",
			"related_links", "rating_sum", "rating_count", "status", "author_id",
			"created_at", "updated_at", "credit_score", "credit_count",
			"high_credit_since", "low_credit_since", "ultra_orange_count", "ultra_orange_expires_at",
			"event_type",
		},
		data: [][]driver.Value{{
			id.String(), "Show", nil, nil, startTime, endTime,
			"{}", float64(0), int64(0), status, nil,
			now, now, int64(0), int64(0), nil, nil, int64(0), nil,
			eventType,
		}},
	}
}

type ultraOrangeStub struct {
	user        repository.User
	eventExists bool
	eventEnd    time.Time
	eventStatus string // 비어 있으면 APPROVED
	balanceOK   bool

	spendAmount  int64
	boosted      bool
	boostMinutes int64
}

func (s *ultraOrangeStub) db(state *stubTxState) *sql.DB {
	return sql.OpenDB(&stubConnector{
		state: state,
		queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
			switch {
			case strings.Contains(query, "FROM users"):
				return userStubRows(s.user), nil
			case strings.Contains(query, "FOR UPDATE"):
				if !s.eventExists {
					return &stubRows{}, nil
				}
				status := s.eventStatus
				if status == "" {
					status = "APPROVED"
				}
				return eventStubRows(uuid.New(), s.eventEnd, status), nil
			case strings.Contains(query, "UPDATE events"):
				s.boosted = true
				s.boostMinutes = args[1].Value.(int64)
				return &stubRows{
					cols: []string{"ultra_orange_count", "ultra_orange_expires_at"},
					data: [][]driver.Value{{args[0].Value, time.Now().Add(time.Hour)}},
				}, nil
			}
			return &stubRows{}, nil
		},
		execFn: func(query string, args []driver.NamedValue) {
			// 잔액 조건(tokens >= amount)을 통과해 실제로 차감된 경우만 기록
			if strings.Contains(query, "SpendUserTokens") && s.balanceOK {
				s.spendAmount = args[0].Value.(int64)
			}
		},
		rowsAffectedFn: func(query string) int64 {
			if strings.Contains(query, "SpendUserTokens") && !s.balanceOK {
				return 0
			}
			return 1
		},
	})
}

func TestUseUltraOrange(t *testing.T) {
	userID, eventID := uuid.New(), uuid.New()
	future := time.Now().Add(48 * time.Hour)

	cases := []struct {
		name       string
		amount     int32
		stub       ultraOrangeStub
		wantErr    error
		wantBoost  bool
		wantCommit bool
	}{
		{"spends balance and boosts event", 3, ultraOrangeStub{user: repository.User{ID: userID, Tokens: 7}, eventExists: true, eventEnd: future, balanceOK: true}, nil, true, true},
		{"banned user is rejected", 3, ultraOrangeStub{user: repository.User{ID: userID, IsBanned: true, Tokens: 10}, eventExists: true, eventEnd: future, balanceOK: true}, ErrUserBanned, false, false},
		{"missing event is not found", 3, ultraOrangeStub{user: repository.User{ID: userID, Tokens: 10}, balanceOK: true}, sql.ErrNoRows, false, false},
		{"pending event is rejected before spending", 3, ultraOrangeStub{user: repository.User{ID: userID, Tokens: 10}, eventExists: true, eventEnd: future, eventStatus: "PENDING", balanceOK: true}, ErrEventNotApproved, false, false},
		{"ended event is rejected", 3, ultraOrangeStub{user: repository.User{ID: userID, Tokens: 10}, eventExists: true, eventEnd: time.Now().Add(-time.Minute), balanceOK: true}, ErrEventAlreadyEnded, false, false},
		{"insufficient balance does not boost", 3, ultraOrangeStub{user: repository.User{ID: userID, Tokens: 1}, eventExists: true, eventEnd: future}, ErrInsufficientUltraOrange, false, false},
		{"admin snaps without spending balance", 3, ultraOrangeStub{user: repository.User{ID: userID, Role: "ADMIN", Tokens: 0}, eventExists: true, eventEnd: future}, nil, true, true},
		{"zero amount is invalid", 0, ultraOrangeStub{user: repository.User{ID: userID, Tokens: 10}}, ErrInvalidUltraOrangeAmount, false, false},
		{"amount over the cap is invalid", MaxUltraOrangePerUse + 1, ultraOrangeStub{user: repository.User{ID: userID, Tokens: 1000}}, ErrInvalidUltraOrangeAmount, false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			stub := c.stub
			state := &stubTxState{}
			db := stub.db(state)
			defer db.Close()
			svc := NewEventService(repository.New(db), db)

			res, err := svc.UseUltraOrange(context.Background(), userID, eventID, c.amount)
			if !errors.Is(err, c.wantErr) {
				t.Fatalf("err = %v, want %v", err, c.wantErr)
			}
			if c.wantErr != nil && stub.spendAmount != 0 {
				t.Fatalf("spent %d UO on a rejected request", stub.spendAmount)
			}
			if stub.boosted != c.wantBoost {
				t.Fatalf("boosted = %v, want %v", stub.boosted, c.wantBoost)
			}
			if (state.committed == 1) != c.wantCommit {
				t.Fatalf("committed = %d, want commit=%v", state.committed, c.wantCommit)
			}
			if c.wantErr != nil {
				return
			}
			wantSpend := int64(c.amount)
			if stub.user.Role == "ADMIN" {
				wantSpend = 0
			}
			if stub.spendAmount != wantSpend || res.Count != c.amount || res.Remaining != stub.user.Tokens || res.ExpiresAt.IsZero() {
				t.Fatalf("unexpected result: spend=%d res=%+v", stub.spendAmount, res)
			}
			if want := int64(c.amount) * 10; stub.boostMinutes != want {
				t.Fatalf("boost minutes = %d, want %d (10 minutes per UO)", stub.boostMinutes, want)
			}
		})
	}
}

func TestListEventsMyActionUltraOrangeOnlyOutsideAttending(t *testing.T) {
	userID := uuid.New()
	for status, want := range map[int32]bool{1: true, 2: false} {
		repo := &fakeEventListRepo{}
		svc := newEventServiceWithListRepo(repo, nil)
		if _, _, err := svc.ListEvents(context.Background(), ListEventsFilter{UserID: &userID, ActionStatus: &status}); err != nil {
			t.Fatalf("ListEvents(status=%d): %v", status, err)
		}
		if got := repo.listMyActionEventsCalls[0].IncludeUltraOrange; got != want {
			t.Fatalf("status=%d IncludeUltraOrange = %v, want %v", status, got, want)
		}
	}
}
