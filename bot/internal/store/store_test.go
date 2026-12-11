package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"
)

func TestStore(t *testing.T) {
	ctx := context.Background()
	s, err := Open(filepath.Join(t.TempDir(), "bot.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	now := time.Now()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(s.Record(ctx, Action{Kind: "thread_post", EventID: "e1", Content: "dry", DryRun: true, At: now}))
	posted, err := s.PostedEvent(ctx, "thread_post", "e1")
	must(err)
	if posted {
		t.Fatal("dry run must not count as posted")
	}

	must(s.Record(ctx, Action{Kind: "thread_post", EventID: "e1", ThreadID: "t1", Content: "real", At: now}))
	must(s.Record(ctx, Action{Kind: "thread_post", EventID: "e2", ThreadID: "t2", Content: "old", At: now.Add(-48 * time.Hour)}))

	posted, err = s.PostedEvent(ctx, "thread_post", "e1")
	must(err)
	if !posted {
		t.Fatal("expected e1 posted")
	}
	n, err := s.CountSince(ctx, "thread_post", now.Add(-24*time.Hour))
	must(err)
	if n != 1 {
		t.Fatalf("CountSince = %d, want 1", n)
	}

	oldest, ok, err := s.OldestSince(ctx, "thread_post", now.Add(-24*time.Hour))
	must(err)
	if !ok || !oldest.Equal(now.UTC().Truncate(time.Second)) {
		t.Fatalf("OldestSince = %v, %v; want %v", oldest, ok, now.UTC().Truncate(time.Second))
	}
	if _, ok, err := s.OldestSince(ctx, "thread_post", now.Add(time.Hour)); err != nil || ok {
		t.Fatalf("OldestSince in the future = ok %v err %v, want none", ok, err)
	}
}

func TestMemory(t *testing.T) {
	ctx := context.Background()
	s, err := Open(filepath.Join(t.TempDir(), "bot.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Now().Truncate(time.Second)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(s.Record(ctx, Action{Kind: "thread_post", EventID: "e1", EventTitle: "公演A", Artist: "A", ThreadID: "t1", Content: "a1", At: now.Add(-2 * time.Hour)}))
	must(s.Record(ctx, Action{Kind: "thread_post", EventID: "e2", EventTitle: "公演B", Artist: "B", ThreadID: "t2", Content: "b1", At: now.Add(-time.Hour)}))
	must(s.Record(ctx, Action{Kind: "thread_post", EventID: "e3", Artist: "A", Content: "dry", DryRun: true, At: now.Add(-2 * time.Hour)}))
	must(s.SetRecommends(ctx, "t1", 4))

	about, err := s.PostsAbout(ctx, "thread_post", "A", 5)
	must(err)
	if len(about) != 1 || about[0].Content != "a1" || about[0].EventTitle != "公演A" || about[0].Recommends == nil || *about[0].Recommends != 4 {
		t.Fatalf("PostsAbout = %+v, want only the real post a1 with 4 recommends", about)
	}
	if none, _ := s.PostsAbout(ctx, "thread_post", "", 5); len(none) != 0 {
		t.Fatal("empty artist must match nothing")
	}
	recent, err := s.RecentPosts(ctx, "thread_post", 1)
	must(err)
	if len(recent) != 1 || recent[0].Content != "b1" || recent[0].Recommends != nil {
		t.Fatalf("RecentPosts = %+v, want newest real post b1 with unknown recommends", recent)
	}
	between, err := s.PostsBetween(ctx, "thread_post", now.Add(-3*time.Hour), now.Add(-90*time.Minute))
	must(err)
	if len(between) != 1 || between[0].ThreadID != "t1" || !between[0].At.Equal(now.Add(-2*time.Hour)) {
		t.Fatalf("PostsBetween = %+v", between)
	}

	must(s.PutDiary(ctx, DiaryEntry{Day: "2026-12-09", Content: "d9"}, now))
	must(s.PutDiary(ctx, DiaryEntry{Day: "2026-12-10", Content: "d10"}, now))
	if has, _ := s.HasDiary(ctx, "2026-12-09"); !has {
		t.Fatal("HasDiary = false")
	}
	diary, err := s.RecentDiary(ctx, 1)
	must(err)
	if len(diary) != 1 || diary[0].Day != "2026-12-10" {
		t.Fatalf("RecentDiary = %+v, want newest day first", diary)
	}

	if _, ok, err := s.LatestReflection(ctx); ok || err != nil {
		t.Fatalf("LatestReflection on empty = ok %v err %v", ok, err)
	}
	must(s.PutReflection(ctx, "old", now.Add(-time.Hour)))
	must(s.PutReflection(ctx, "new", now))
	r, ok, err := s.LatestReflection(ctx)
	must(err)
	if !ok || r.Content != "new" || !r.At.Equal(now) {
		t.Fatalf("LatestReflection = %+v %v", r, ok)
	}
}

// A log written before the bot had memory must open, keep its rows, and gain the new columns.
func TestOpenUpgradesOldLog(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "bot.db")
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec(`CREATE TABLE actions (
		id INTEGER PRIMARY KEY AUTOINCREMENT, kind TEXT NOT NULL, event_id TEXT NOT NULL, thread_id TEXT,
		content TEXT NOT NULL, dry_run INTEGER NOT NULL, created_at TEXT NOT NULL);
		INSERT INTO actions (kind, event_id, thread_id, content, dry_run, created_at)
		VALUES ('thread_post', 'e1', 't1', 'first', 0, '2026-12-10T11:00:00Z');`); err != nil {
		t.Fatal(err)
	}
	old.Close()

	for range 2 { // reopening must not try to add the columns again
		s, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		posts, err := s.RecentPosts(ctx, "thread_post", 5)
		s.Close()
		if err != nil {
			t.Fatal(err)
		}
		if len(posts) != 1 || posts[0].Content != "first" || posts[0].EventTitle != "" || posts[0].Recommends != nil {
			t.Fatalf("posts after upgrade = %+v", posts)
		}
	}

	// The upgraded log takes replies (target_user) and handled notifications.
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Now()
	if err := s.Record(ctx, Action{Kind: "thread_reply", EventID: "e1", TargetUser: "u1", Content: "x", At: now}); err != nil {
		t.Fatal(err)
	}
	if n, err := s.CountRepliesTo(ctx, "thread_reply", "u1", now.Add(-time.Hour)); err != nil || n != 1 {
		t.Fatalf("CountRepliesTo after upgrade = %d, %v", n, err)
	}
	if err := s.PutHandled(ctx, "n1", "replied", false, now); err != nil {
		t.Fatal(err)
	}
}

func TestHandledNotifications(t *testing.T) {
	ctx := context.Background()
	s, err := Open(filepath.Join(t.TempDir(), "bot.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Now()

	if err := s.PutHandled(ctx, "n1", "replied", true, now); err != nil {
		t.Fatal(err)
	}
	if h, _ := s.Handled(ctx, "n1", true); !h {
		t.Fatal("dry-run decision must count in dry-run mode")
	}
	if h, _ := s.Handled(ctx, "n1", false); h {
		t.Fatal("dry-run decision must not count once posting is on")
	}
	if err := s.PutHandled(ctx, "n1", "replied", false, now); err != nil {
		t.Fatal(err)
	}
	if h, _ := s.Handled(ctx, "n1", false); !h {
		t.Fatal("real decision must count")
	}

	for _, a := range []Action{
		{Kind: "thread_reply", EventID: "e", TargetUser: "u1", Content: "x", At: now},
		{Kind: "thread_reply", EventID: "e", TargetUser: "u1", Content: "x", DryRun: true, At: now},
		{Kind: "thread_reply", EventID: "e", TargetUser: "u2", Content: "x", At: now},
	} {
		if err := s.Record(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := s.CountRepliesTo(ctx, "thread_reply", "u1", now.Add(-time.Hour)); err != nil || n != 1 {
		t.Fatalf("CountRepliesTo = %d, %v; want 1 real reply to u1", n, err)
	}
}

func TestUserNotes(t *testing.T) {
	ctx := context.Background()
	s, err := Open(filepath.Join(t.TempDir(), "bot.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	nov := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	dec := nov.AddDate(0, 1, 0)
	for i, said := range []string{"一", "二", "三", "四"} {
		must(s.Record(ctx, Action{Kind: "thread_reply", EventID: "e", EventTitle: "公演", TargetUser: "u1",
			UserSaid: said, Content: "返事" + said, At: nov.Add(time.Duration(10+i*10) * 24 * time.Hour)})) // 11-11, 11-21, 12-01, 12-11
	}
	got, err := s.ExchangesWith(ctx, "thread_reply", "u1", 3)
	must(err)
	if len(got) != 3 || got[0].UserSaid != "二" || got[2].UserSaid != "四" || got[2].Replied != "返事四" || got[0].EventTitle != "公演" || got[0].User != "u1" {
		t.Fatalf("ExchangesWith = %+v, want the newest three, oldest first", got)
	}
	before, err := s.ExchangesBefore(ctx, "thread_reply", dec)
	must(err)
	if len(before) != 2 || before[0].UserSaid != "一" {
		t.Fatalf("ExchangesBefore = %+v, want November's two", before)
	}

	must(s.PutMonthNote(ctx, "thread_reply", "u1", "2026-11", "十一月のメモ", nov, dec, dec))
	if err := s.PutMonthNote(ctx, "thread_reply", "u1", "2026-11", "again", nov, dec, dec); err == nil {
		t.Fatal("a month must be summarized once")
	}
	got, err = s.ExchangesWith(ctx, "thread_reply", "u1", 10)
	must(err)
	if len(got) != 2 || got[0].UserSaid != "三" {
		t.Fatalf("after the month note, ExchangesWith = %+v, want only December's", got)
	}
	// The bot's own replies stay in the log for caps.
	if n, err := s.CountRepliesTo(ctx, "thread_reply", "u1", nov); err != nil || n != 4 {
		t.Fatalf("CountRepliesTo after summarizing = %d, %v; want 4", n, err)
	}

	must(s.PutMonthNote(ctx, "thread_reply", "u1", "2026-10", "十月のメモ", nov, nov, dec))
	must(s.PutMonthNote(ctx, "thread_reply", "u2", "2026-11", "別の人", nov, nov, dec))
	users, err := s.UsersWithMonthNotes(ctx, 2)
	must(err)
	if len(users) != 1 || users[0] != "u1" {
		t.Fatalf("UsersWithMonthNotes(2) = %v", users)
	}
	must(s.CondenseNotes(ctx, "u1", "まとめ", dec))
	must(s.PutMonthNote(ctx, "thread_reply", "u1", "2026-12", "十二月のメモ", dec, dec, dec))
	notes, err := s.UserNotes(ctx, "u1")
	must(err)
	if len(notes) != 2 || notes[0] != (UserNote{YearNote, "まとめ"}) || notes[1].Period != "2026-12" {
		t.Fatalf("UserNotes = %+v, want the year note then December", notes)
	}
	if users, _ := s.UsersWithMonthNotes(ctx, 2); len(users) != 0 {
		t.Fatalf("the year note must not count as a month: %v", users)
	}
}
