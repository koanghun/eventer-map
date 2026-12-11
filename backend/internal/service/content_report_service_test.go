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
	"eventer-map-backend/internal/store"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

type reportStub struct {
	user          repository.User
	targetAuthor  uuid.UUID
	targetMissing bool
	reportsLast24 int64
	admins        []uuid.UUID
	duplicate     bool
	dismissed     int64 // rows a dismiss updates

	reported []driver.NamedValue
	notified [][]driver.NamedValue
	execs    []string
}

func (s *reportStub) db(state *stubTxState) *sql.DB {
	now := time.Now().UTC()
	return sql.OpenDB(&stubConnector{
		state: state,
		queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
			switch {
			case strings.Contains(query, "FROM users") && strings.Contains(query, "role = 'ADMIN' AND is_banned"):
				rows := &stubRows{cols: []string{"id"}}
				for _, a := range s.admins {
					rows.data = append(rows.data, []driver.Value{a.String()})
				}
				return rows, nil
			case strings.Contains(query, "FROM users"):
				return userStubRows(s.user), nil
			case strings.Contains(query, "COUNT(*)::int FROM content_reports"):
				return &stubRows{cols: []string{"count"}, data: [][]driver.Value{{s.reportsLast24}}}, nil
			case strings.Contains(query, "INSERT INTO content_reports"):
				if s.duplicate {
					return nil, &pq.Error{Code: "23505", Constraint: "uq_content_reports_thread"}
				}
				s.reported = args
				return &stubRows{
					cols: []string{"id", "reporter_id", "target_kind", "thread_id", "reply_id", "target_author_id", "target_content",
						"reason", "note", "status", "resolved_by", "resolved_at", "created_at"},
					data: [][]driver.Value{{uuid.NewString(), s.user.ID.String(), args[1].Value, args[2].Value, args[3].Value, args[4].Value,
						args[5].Value, args[6].Value, args[7].Value, "OPEN", nil, nil, now}},
				}, nil
			case strings.Contains(query, "FROM event_thread_replies"):
				if s.targetMissing {
					return &stubRows{}, nil
				}
				return &stubRows{
					cols: []string{"id", "thread_id", "author_id", "content", "created_at"},
					data: [][]driver.Value{{uuid.NewString(), uuid.NewString(), s.targetAuthor.String(), "reply body", now}},
				}, nil
			case strings.Contains(query, "FROM event_threads"):
				if s.targetMissing {
					return &stubRows{}, nil
				}
				return &stubRows{
					cols: []string{"id", "event_id", "author_id", "content", "recommend_count", "created_at", "updated_at"},
					data: [][]driver.Value{{uuid.NewString(), uuid.NewString(), s.targetAuthor.String(), "thread body", int64(0), now, now}},
				}, nil
			}
			return &stubRows{}, nil
		},
		execFn: func(query string, args []driver.NamedValue) {
			s.execs = append(s.execs, query)
			if strings.Contains(query, "INSERT INTO user_notifications") {
				if !strings.Contains(query, "kind = 'REPORT'") || !strings.Contains(query, "read_at = NULL") {
					panic("report notifications must use the upserting query")
				}
				s.notified = append(s.notified, args)
			}
		},
		rowsAffectedFn: func(query string) int64 {
			if strings.Contains(query, "SET status = 'DISMISSED'") {
				return s.dismissed
			}
			return 1
		},
	})
}

func TestReportRejections(t *testing.T) {
	me := uuid.New()
	cases := []struct {
		name   string
		stub   reportStub
		reason string
		note   string
		reply  bool
		want   error
	}{
		{"unknown reason", reportStub{user: repository.User{ID: me}}, "RUDE", "", false, ErrInvalidReport},
		{"note too long", reportStub{user: repository.User{ID: me}}, "SPAM", strings.Repeat("あ", maxReportNoteRunes+1), false, ErrInvalidReport},
		{"banned user", reportStub{user: repository.User{ID: me, IsBanned: true}}, "SPAM", "", false, ErrUserBanned},
		{"own thread", reportStub{user: repository.User{ID: me}, targetAuthor: me}, "SPAM", "", false, ErrCannotReportOwn},
		{"own reply", reportStub{user: repository.User{ID: me}, targetAuthor: me}, "SPAM", "", true, ErrCannotReportOwn},
		{"missing thread", reportStub{user: repository.User{ID: me}, targetMissing: true}, "SPAM", "", false, ErrThreadNotFound},
		{"missing reply", reportStub{user: repository.User{ID: me}, targetMissing: true}, "SPAM", "", true, ErrReplyNotFound},
		{"bot daily cap", reportStub{user: repository.User{ID: me, Role: RoleBot}, reportsLast24: BotReportDailyLimit}, "SPAM", "", false, ErrBotRateLimited},
		{"duplicate", reportStub{user: repository.User{ID: me}, duplicate: true}, "SPAM", "", false, ErrAlreadyReported},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			state := &stubTxState{}
			db := c.stub.db(state)
			defer db.Close()
			svc := NewThreadService(store.New(db))
			var err error
			if c.reply {
				err = svc.ReportReply(context.Background(), uuid.New(), me, c.reason, c.note)
			} else {
				err = svc.ReportThread(context.Background(), uuid.New(), me, c.reason, c.note)
			}
			if !errors.Is(err, c.want) {
				t.Fatalf("err = %v, want %v", err, c.want)
			}
			if state.committed != 0 || len(c.stub.notified) != 0 {
				t.Fatalf("rejected report committed %d transaction(s), %d notification(s)", state.committed, len(c.stub.notified))
			}
		})
	}
}

func TestReportSavesSnapshotAndNotifiesAdmins(t *testing.T) {
	me, author, admin1, admin2 := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	for _, reply := range []bool{false, true} {
		stub := reportStub{user: repository.User{ID: me, Role: RoleBot}, targetAuthor: author, admins: []uuid.UUID{admin1, admin2},
			reportsLast24: BotReportDailyLimit - 1}
		state := &stubTxState{}
		db := stub.db(state)
		svc := NewThreadService(store.New(db))
		var err error
		if reply {
			err = svc.ReportReply(context.Background(), uuid.New(), me, "HARASSMENT", "  マネちゃん〜  ")
		} else {
			err = svc.ReportThread(context.Background(), uuid.New(), me, "HARASSMENT", "  マネちゃん〜  ")
		}
		db.Close()
		if err != nil {
			t.Fatalf("reply=%v: err = %v", reply, err)
		}
		if state.committed != 1 {
			t.Fatalf("reply=%v: committed = %d, want 1", reply, state.committed)
		}
		wantKind, wantContent := ReportTargetThread, "thread body"
		if reply {
			wantKind, wantContent = ReportTargetReply, "reply body"
		}
		got := stub.reported
		if got[1].Value != wantKind || got[5].Value != wantContent || got[6].Value != "HARASSMENT" || got[7].Value != "マネちゃん〜" {
			t.Fatalf("reply=%v: insert args = %v", reply, got)
		}
		if (got[3].Value != nil) != reply {
			t.Fatalf("reply=%v: reply_id = %v", reply, got[3].Value)
		}
		if len(stub.notified) != 2 {
			t.Fatalf("reply=%v: notifications = %d, want one per admin", reply, len(stub.notified))
		}
		for i, admin := range []uuid.UUID{admin1, admin2} {
			n := stub.notified[i]
			if n[0].Value != admin.String() || n[1].Value != me.String() {
				t.Fatalf("reply=%v: notification %d args = %v", reply, i, n)
			}
		}
	}
}

func TestReportAdminOnly(t *testing.T) {
	user := reportStub{user: repository.User{ID: uuid.New()}}
	db := user.db(&stubTxState{})
	defer db.Close()
	svc := NewThreadService(store.New(db))
	if _, _, err := svc.ListReports(context.Background(), user.user.ID, "", "", 20); !errors.Is(err, ErrReportsForbidden) {
		t.Fatalf("ListReports by a user: err = %v", err)
	}
	if err := svc.DismissReport(context.Background(), uuid.New(), user.user.ID); !errors.Is(err, ErrReportsForbidden) {
		t.Fatalf("DismissReport by a user: err = %v", err)
	}

	banned := reportStub{user: repository.User{ID: uuid.New(), Role: "ADMIN", IsBanned: true}}
	bdb := banned.db(&stubTxState{})
	defer bdb.Close()
	if _, _, err := NewThreadService(store.New(bdb)).ListReports(context.Background(), banned.user.ID, "", "", 20); !errors.Is(err, ErrReportsForbidden) {
		t.Fatalf("ListReports by a banned admin: err = %v", err)
	}

	admin := reportStub{user: repository.User{ID: uuid.New(), Role: "ADMIN"}}
	adb := admin.db(&stubTxState{})
	defer adb.Close()
	asvc := NewThreadService(store.New(adb))
	if _, _, err := asvc.ListReports(context.Background(), admin.user.ID, "BOGUS", "", 20); !errors.Is(err, ErrInvalidReport) {
		t.Fatalf("ListReports with bad status: err = %v", err)
	}
	if err := asvc.DismissReport(context.Background(), uuid.New(), admin.user.ID); !errors.Is(err, ErrReportNotFound) {
		t.Fatalf("dismissing a handled report: err = %v", err)
	}
	admin.dismissed = 1
	if err := asvc.DismissReport(context.Background(), uuid.New(), admin.user.ID); err != nil {
		t.Fatalf("DismissReport: %v", err)
	}
}

func TestDeletionSettlesOpenReports(t *testing.T) {
	admin := uuid.New()
	for _, reply := range []bool{false, true} {
		stub := reportStub{user: repository.User{ID: admin, Role: "ADMIN"}, targetAuthor: uuid.New()}
		state := &stubTxState{}
		db := stub.db(state)
		svc := NewThreadService(store.New(db))
		var err error
		if reply {
			err = svc.DeleteReply(context.Background(), uuid.New(), admin)
		} else {
			err = svc.DeleteThread(context.Background(), uuid.New(), admin)
		}
		db.Close()
		if err != nil {
			t.Fatalf("reply=%v: delete: %v", reply, err)
		}
		if state.committed != 1 {
			t.Fatalf("reply=%v: committed = %d, want the settle and the delete in one transaction", reply, state.committed)
		}
		settled := -1
		deleted := -1
		for i, q := range stub.execs {
			if strings.Contains(q, "UPDATE content_reports") && strings.Contains(q, "RESOLVED") {
				settled = i
			}
			if strings.HasPrefix(strings.TrimSpace(strings.SplitN(q, "\n", 3)[1]), "DELETE FROM event_thread") {
				deleted = i
			}
		}
		if settled < 0 || deleted < 0 || settled > deleted {
			t.Fatalf("reply=%v: settle at %d, delete at %d; want the reports settled before the delete:\n%s", reply, settled, deleted, strings.Join(stub.execs, "\n---\n"))
		}
	}
}
