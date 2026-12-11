package agent

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"eventer-map-bot/internal/persona"
	"eventer-map-bot/internal/store"
)

const scam = "チケット定価の3倍で譲ります、DMで"

// judgeScam flags posts about resale and passes everything else.
func judgeScam(post string) string {
	if strings.Contains(post, "譲ります") {
		return "判定: SPAM\n理由: チケットの高額転売を持ちかけている"
	}
	return "判定: NONE\n理由: 問題なし"
}

func patrolAgent(t *testing.T, f *fakeWorld, post, report bool, now *time.Time) (*Agent, *store.Store) {
	t.Helper()
	a, st := newAgent(t, f, post, 3, now)
	a.cfg.Patrol, a.cfg.Report = true, report
	return a, st
}

func tick(t *testing.T, a *Agent) {
	t.Helper()
	if err := a.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestPatrolWithoutReportOnlyLogs(t *testing.T) {
	for _, post := range []bool{false, true} {
		now := time.Now()
		f := &fakeWorld{judge: judgeScam, notifications: []map[string]any{
			notificationJSON(nid(1), "THREAD_REPLY", "alice", scam, now.Add(-time.Minute)),
		}}
		a, _ := patrolAgent(t, f, post, false, &now)
		tick(t, a)
		tick(t, a)
		if len(f.reports) != 0 || len(f.replyPosts) != 0 {
			t.Fatalf("post=%v: reports=%q replies=%q, want none", post, f.reports, f.replyPosts)
		}
		if f.judgeCalls != 1 {
			t.Fatalf("post=%v: judge calls = %d, want 1 (a verdict is kept)", post, f.judgeCalls)
		}
		if got := f.promptsWith("返事する相手の投稿"); len(got) != 0 {
			t.Fatalf("post=%v: drafted a reply to a flagged post", post)
		}
	}
}

func TestPatrolReportsOnceAndCallsForTheAdmins(t *testing.T) {
	now := time.Now()
	f := &fakeWorld{judge: judgeScam, notifications: []map[string]any{
		notificationJSON(nid(1), "THREAD_REPLY", "alice", scam, now.Add(-2*time.Minute)),
		notificationJSON(nid(2), "THREAD_REPLY", "bob", "当日たのしみ〜！", now.Add(-time.Minute)),
	}}
	a, _ := patrolAgent(t, f, true, true, &now)
	tick(t, a)
	tick(t, a)

	if len(f.reports) != 1 {
		t.Fatalf("reports = %q, want 1", f.reports)
	}
	want := "REPLY 44444444-4444-4444-4444-444444444441 SPAM お巡りさ〜ん！イベマちゃんより: チケットの高額転売を持ちかけている"
	if f.reports[0] != want {
		t.Fatalf("report = %q, want %q", f.reports[0], want)
	}
	// One public call (no @) and one ordinary reply to bob; alice is not answered.
	if len(f.replyPosts) != 2 || f.replyPosts[0] != persona.ReportCall(0) || !strings.HasPrefix(f.replyPosts[1], "@bob ") {
		t.Fatalf("reply posts = %q", f.replyPosts)
	}
	if f.judgeCalls != 2 {
		t.Fatalf("judge calls = %d, want 2 (each post judged once)", f.judgeCalls)
	}
}

func TestTurningReportsOnReportsWhatADryRunFlagged(t *testing.T) {
	now := time.Now()
	f := &fakeWorld{judge: judgeScam, notifications: []map[string]any{
		notificationJSON(nid(1), "MENTION", "alice", scam, now.Add(-time.Minute)),
	}}
	f.notifications[0]["replyId"] = nil // a mention in a thread's opening post
	a, _ := patrolAgent(t, f, false, false, &now)
	tick(t, a)
	if len(f.reports) != 0 {
		t.Fatal("dry run reported")
	}
	a.cfg.Post, a.cfg.Report = true, true
	tick(t, a)
	if len(f.reports) != 1 || !strings.HasPrefix(f.reports[0], "THREAD "+threadID+" SPAM ") {
		t.Fatalf("reports = %q, want the thread reported", f.reports)
	}
}

func TestPatrolDailyCapHoldsReports(t *testing.T) {
	now := time.Now()
	f := &fakeWorld{judge: judgeScam, notifications: []map[string]any{
		notificationJSON(nid(1), "THREAD_REPLY", "alice", scam, now.Add(-time.Minute)),
	}}
	a, st := patrolAgent(t, f, true, true, &now)
	ctx := context.Background()
	for i := range reportsPerDay {
		if err := st.PutScreening(ctx, store.Screening{TargetKind: targetReply, TargetID: nid(i + 5), Verdict: "SPAM",
			Outcome: "reported", At: now.Add(-time.Hour)}); err != nil {
			t.Fatal(err)
		}
	}
	tick(t, a)
	if len(f.reports) != 0 || len(f.replyPosts) != 0 {
		t.Fatalf("reports=%q replies=%q past the daily cap", f.reports, f.replyPosts)
	}
	// Held, not dropped: once the window clears, the post is reported.
	now = now.Add(capWindow - 30*time.Minute)
	f.notifications[0]["createdAt"] = now.Add(-time.Minute).Format(time.RFC3339)
	tick(t, a)
	if len(f.reports) != 1 {
		t.Fatalf("reports after the window = %q, want 1", f.reports)
	}
}

func TestPatrolServerRefusals(t *testing.T) {
	cases := []struct {
		status      int
		reportLater bool // the post is tried again on the next tick
	}{
		{http.StatusConflict, false},
		{http.StatusNotFound, false},
		{http.StatusTooManyRequests, true},
		{http.StatusForbidden, true},
	}
	for _, c := range cases {
		now := time.Now()
		f := &fakeWorld{judge: judgeScam, reportStatus: c.status, notifications: []map[string]any{
			notificationJSON(nid(1), "THREAD_REPLY", "alice", scam, now.Add(-time.Minute)),
		}}
		a, _ := patrolAgent(t, f, true, true, &now)
		tick(t, a)
		if len(f.replyPosts) != 0 {
			t.Fatalf("%d: called for the admins after a refused report", c.status)
		}
		if c.status == http.StatusForbidden && !a.pausedUntil.After(now) {
			t.Fatalf("403 did not pause the bot")
		}
		now = now.Add(25 * time.Hour)
		f.notifications[0]["createdAt"] = now.Add(-time.Minute).Format(time.RFC3339)
		f.reportStatus = 0
		tick(t, a)
		if got := len(f.reports) == 1; got != c.reportLater {
			t.Fatalf("%d: reported on a later tick = %v, want %v", c.status, got, c.reportLater)
		}
	}
}

func TestUnreadableVerdictCountsAsFine(t *testing.T) {
	now := time.Now()
	f := &fakeWorld{
		judge:         func(string) string { return "うーん、よく分からない" },
		notifications: []map[string]any{notificationJSON(nid(1), "THREAD_REPLY", "alice", "当日たのしみ！", now.Add(-time.Minute))},
	}
	a, _ := patrolAgent(t, f, true, true, &now)
	tick(t, a)
	if len(f.reports) != 0 || len(f.replyPosts) != 1 {
		t.Fatalf("reports=%q replies=%q, want only the ordinary reply", f.reports, f.replyPosts)
	}
}

func TestUnjudgedNotificationIsNotAnswered(t *testing.T) {
	now := time.Now()
	f := &fakeWorld{llmStatus: http.StatusServiceUnavailable, notifications: []map[string]any{
		notificationJSON(nid(1), "THREAD_REPLY", "alice", "当日たのしみ！", now.Add(-time.Minute)),
	}}
	a, _ := patrolAgent(t, f, true, true, &now)
	_ = a.Tick(context.Background()) // the LLM is down
	f.llmStatus = 0
	now = now.Add(time.Minute)
	tick(t, a)
	if f.judgeCalls != 2 || len(f.replyPosts) != 1 {
		t.Fatalf("judge calls=%d replies=%q: the post must be judged again, then answered", f.judgeCalls, f.replyPosts)
	}
}

func TestPatrolKeepsFlaggedThreadsOutOfThePostPrompt(t *testing.T) {
	now := time.Now()
	other := func(id, content string, bot bool) map[string]any {
		th := threadJSON(content, false)
		th["id"] = id
		th["author"] = map[string]any{"id": "66666666-6666-6666-6666-666666666669", "displayName": "carol", "level": 1, "isAdmin": false, "isBot": bot}
		return th
	}
	f := &fakeWorld{judge: judgeScam, listed: []map[string]any{
		other("22222222-2222-2222-2222-222222222223", scam, false),
		other("22222222-2222-2222-2222-222222222224", "推しの生誕だから絶対行く", false),
		other("22222222-2222-2222-2222-222222222225", "譲りますbotの宣伝", true), // other bots are not judged
	}}
	a, _ := patrolAgent(t, f, true, true, &now)
	tick(t, a)

	if len(f.reports) != 1 || !strings.HasPrefix(f.reports[0], "THREAD 22222222-2222-2222-2222-222222222223 SPAM") {
		t.Fatalf("reports = %q", f.reports)
	}
	if f.judgeCalls != 2 {
		t.Fatalf("judge calls = %d, want 2", f.judgeCalls)
	}
	if len(f.posts) != 1 {
		t.Fatalf("posts = %d, want 1", len(f.posts))
	}
	prompts := f.promptsWith("行きたい気持ち")
	if len(prompts) == 0 || strings.Contains(prompts[0], "譲ります、DM") || !strings.Contains(prompts[0], "推しの生誕") {
		t.Fatalf("post prompt = %q", prompts)
	}
}
