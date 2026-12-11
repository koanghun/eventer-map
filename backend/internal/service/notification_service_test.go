package service

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"strings"
	"testing"
	"time"

	"eventer-map-backend/internal/store"

	"github.com/google/uuid"
)

func notificationRows(n int) *stubRows {
	rows := &stubRows{cols: make([]string, 15)}
	base := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	for i := 0; i < n; i++ {
		rows.data = append(rows.data, []driver.Value{
			uuid.NewString(), NotificationKindThreadReply, uuid.NewString(), uuid.NewString(), uuid.NewString(),
			base.Add(-time.Duration(i) * time.Minute), nil, uuid.NewString(), "Fes", "hi", "alice", int64(0), false, false, "",
		})
	}
	return rows
}

func notificationStubStore(listed int, exec func(string, []driver.NamedValue)) Store {
	return store.New(sql.OpenDB(&stubConnector{
		state: &stubTxState{},
		queryFn: func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			if strings.Contains(query, "COUNT(*)::int FROM user_notifications") {
				return &stubRows{cols: []string{"count"}, data: [][]driver.Value{{int64(listed)}}}, nil
			}
			return notificationRows(listed), nil
		},
		execFn: exec,
	}))
}

func TestNotificationListPaging(t *testing.T) {
	ctx := context.Background()
	page, err := NewNotificationService(notificationStubStore(3, nil)).List(ctx, uuid.New(), "", 2, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Notifications) != 2 || page.NextCursor == nil || page.UnreadCount != 3 {
		t.Fatalf("page = %d items, cursor %v, unread %d; want 2 items with a cursor", len(page.Notifications), page.NextCursor, page.UnreadCount)
	}
	c, err := decodeReplyCursor(*page.NextCursor)
	if err != nil || c.ID != page.Notifications[1].ID {
		t.Fatalf("cursor = %+v, %v; want last item %s", c, err, page.Notifications[1].ID)
	}

	page, err = NewNotificationService(notificationStubStore(2, nil)).List(ctx, uuid.New(), "", 2, false)
	if err != nil || page.NextCursor != nil {
		t.Fatalf("exact page: cursor %v, err %v; want no cursor", page.NextCursor, err)
	}

	if _, err := NewNotificationService(notificationStubStore(0, nil)).List(ctx, uuid.New(), "garbage!", 2, false); !errors.Is(err, ErrInvalidThreadCursor) {
		t.Fatalf("garbage cursor err = %v", err)
	}
}

func TestNotificationMarkReadNeverPassesNow(t *testing.T) {
	past := time.Now().Add(-time.Hour).UTC()
	future := time.Now().Add(time.Hour)
	cases := []struct {
		name       string
		readBefore *time.Time
		wantPast   bool
	}{
		{"nil uses now", nil, false},
		{"future is capped to now", &future, false},
		{"past is kept", &past, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got time.Time
			st := notificationStubStore(0, func(query string, args []driver.NamedValue) {
				if strings.Contains(query, "UPDATE user_notifications") {
					got = args[1].Value.(time.Time)
				}
			})
			start := time.Now()
			if err := NewNotificationService(st).MarkRead(context.Background(), uuid.New(), c.readBefore); err != nil {
				t.Fatal(err)
			}
			if c.wantPast {
				if !got.Equal(past) {
					t.Fatalf("readBefore = %v, want %v", got, past)
				}
				return
			}
			if got.Before(start.Add(-time.Second)) || got.After(time.Now()) {
				t.Fatalf("readBefore = %v, want now", got)
			}
		})
	}
}
