package store

import (
	"context"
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
