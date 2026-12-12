package agent

import (
	"context"
	"strings"
	"testing"
	"time"

	"eventer-map-bot/internal/store"
)

const freshThreadID = "22222222-2222-2222-2222-22222222222a"

// userThread is a thread another person wrote on the default event.
func userThread(id, content string, age time.Duration, now time.Time) map[string]any {
	th := threadJSON(content, false)
	th["id"] = id
	th["createdAt"] = now.Add(-age).Format(time.RFC3339)
	th["author"] = map[string]any{"id": "66666666-6666-6666-6666-66666666666a", "displayName": "carol", "level": 1, "isAdmin": false, "isBot": false}
	return th
}

func TestChimesInOnceOnAFreshThreadOnItsEvent(t *testing.T) {
	now := time.Now()
	f := &fakeWorld{mine: true, listed: []map[string]any{userThread(freshThreadID, "初参戦です！緊張する〜", time.Hour, now)}}
	a, st := newAgent(t, f, true, &now)
	tick(t, a)
	now = now.Add(30 * time.Minute)
	tick(t, a)

	if len(f.replyPosts) != 1 || strings.HasPrefix(f.replyPosts[0], "@") {
		t.Fatalf("reply posts = %q, want one chime-in without a mention", f.replyPosts)
	}
	prompts := f.promptsWith("返事する相手の投稿")
	if len(prompts) != 1 || !strings.Contains(prompts[0], "初参戦です") {
		t.Fatalf("chime prompts = %q", prompts)
	}
	if n, _ := st.CountChimesSince(context.Background(), now.Add(-time.Hour*2), false); n != 1 {
		t.Fatalf("chimes recorded = %d, want 1", n)
	}
}

func TestChimeSkipsThreadsItShouldLeaveAlone(t *testing.T) {
	cases := map[string]func(now time.Time, f *fakeWorld){
		"old thread": func(now time.Time, f *fakeWorld) {
			f.listed = []map[string]any{userThread(freshThreadID, "初参戦です！", chimeThreadAge+time.Hour, now)}
		},
		"another bot": func(now time.Time, f *fakeWorld) {
			th := userThread(freshThreadID, "初参戦です！", time.Hour, now)
			th["author"].(map[string]any)["isBot"] = true
			f.listed = []map[string]any{th}
		},
		"a skip rule": func(now time.Time, f *fakeWorld) {
			f.listed = []map[string]any{userThread(freshThreadID, "連絡はabc@example.comまで", time.Hour, now)}
		},
		"already replied": func(now time.Time, f *fakeWorld) {
			f.listed = []map[string]any{userThread(freshThreadID, "初参戦です！", time.Hour, now)}
			f.threadReplies = []map[string]any{{"id": "44444444-4444-4444-4444-444444444440", "threadId": freshThreadID,
				"content": "わかる〜", "isMine": true, "createdAt": now.Format(time.RFC3339)}}
		},
		"flagged by patrol": func(now time.Time, f *fakeWorld) {
			f.listed = []map[string]any{userThread(freshThreadID, scam, time.Hour, now)}
			f.judge = judgeScam
		},
	}
	for name, setup := range cases {
		now := time.Now()
		f := &fakeWorld{mine: true}
		setup(now, f)
		a, _ := newAgent(t, f, true, &now)
		a.cfg.Patrol = f.judge != nil // patrol alone would also keep other bots out
		tick(t, a)
		if len(f.promptsWith("返事する相手の投稿")) != 0 {
			t.Fatalf("%s: drafted a chime-in", name)
		}
	}
}

func TestChimeDailyCapIsSeparateFromAskedReplies(t *testing.T) {
	now := time.Now()
	f := &fakeWorld{
		mine:          true,
		listed:        []map[string]any{userThread(freshThreadID, "初参戦です！", time.Hour, now)},
		notifications: []map[string]any{mention(1, "alice", now.Add(-time.Minute))},
	}
	a, st := newAgent(t, f, true, &now)
	a.cfg.MaxRepliesPerDay = 1
	ctx := context.Background()
	for i := range chimesPerDay {
		if err := st.Record(ctx, store.Action{Kind: kindThreadReply, EventID: eventID, TargetUser: "u", Chimed: nid(i),
			ThreadID: "r", Content: "x", At: now.Add(-time.Hour)}); err != nil {
			t.Fatal(err)
		}
	}
	tick(t, a)
	// The asked reply goes out though chime-ins already exceed MaxRepliesPerDay; no sixth chime-in.
	if len(f.replyPosts) != 1 || !strings.HasPrefix(f.replyPosts[0], "@alice ") {
		t.Fatalf("reply posts = %q, want only the answer to alice", f.replyPosts)
	}
}

func TestChimeDryRunDraftsOnceAndNeverPosts(t *testing.T) {
	now := time.Now()
	f := &fakeWorld{listed: []map[string]any{userThread(freshThreadID, "初参戦です！", time.Hour, now)}}
	a, _ := newAgent(t, f, false, &now)
	tick(t, a)
	tick(t, a)
	if len(f.replyPosts) != 0 || len(f.promptsWith("返事する相手の投稿")) != 1 {
		t.Fatalf("replies=%q drafts=%d, want 0 posted and 1 draft", f.replyPosts, len(f.promptsWith("返事する相手の投稿")))
	}
	// Turning posting on chimes in for real where the dry run only drafted.
	a.cfg.Post = true
	f.loc = trip(eventID, now.Add(-time.Hour), time.Hour)
	tick(t, a)
	if len(f.replyPosts) != 1 {
		t.Fatalf("reply posts after --post = %q, want 1", f.replyPosts)
	}
}
