package agent

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"eventer-map-bot/internal/api"
	"eventer-map-bot/internal/eventer"
	"eventer-map-bot/internal/persona"
	"eventer-map-bot/internal/store"
)

// Patrol: the LLM judges the other users' posts the bot reads; code decides whether to report.
const (
	judgesPerTick    = 6 // LLM verdicts per tick; unjudged posts wait for the next one
	reportsPerDay    = 3 // real reports per rolling 24h; the server allows 5
	judgeMaxTokens   = 120
	judgeTemperature = 0

	targetThread = "THREAD"
	targetReply  = "REPLY"
)

// target is a post another user wrote that the bot has read.
type target struct {
	kind     string // targetThread or targetReply
	id       openapi_types.UUID
	threadID openapi_types.UUID // where the public call goes
	content  string
}

// live reports whether flagged posts are reported for real; otherwise they are only logged.
func (a *Agent) live() bool { return a.cfg.Post && a.cfg.Report }

// patrol judges each target once and reports what the LLM flags, within the local and server caps.
// A 403 pauses the bot; the caller checks pausedUntil afterwards.
func (a *Agent) patrol(ctx context.Context, now time.Time, targets []target) error {
	live := a.live()
	for _, t := range targets {
		_, done, err := a.store.Screened(ctx, t.kind, t.id.String(), live)
		if err != nil {
			return err
		}
		if done {
			continue
		}
		if a.judged >= judgesPerTick {
			return nil
		}
		a.judged++
		out, err := a.llm.Chat(ctx, persona.JudgeMessages(t.content), judgeMaxTokens, judgeTemperature)
		if err != nil {
			return fmt.Errorf("judge %s %s: %w", t.kind, t.id, err) // LLM unreachable: judged next tick
		}
		sc := store.Screening{TargetKind: t.kind, TargetID: t.id.String(), Verdict: store.VerdictNone, Outcome: "ok", DryRun: !live, At: now}
		verdict, why, ok := persona.ParseVerdict(out)
		switch {
		case !ok:
			// An answer off the format is not a verdict; the post is treated as fine rather than guessed at.
			a.cfg.Logf("judge answer unreadable for %s %s: %q", t.kind, t.id, out)
			sc.Outcome = "unreadable"
		case verdict != store.VerdictNone:
			sc.Verdict, sc.Why = verdict, why
			if !live {
				sc.Outcome = "would report"
				a.cfg.Logf("[dry-run] would report %s %s as %s: %s", t.kind, t.id, verdict, why)
			} else if sc.Outcome, sc.DryRun, err = a.fileReport(ctx, now, t, verdict, why); err != nil {
				return err
			}
		}
		if err := a.store.PutScreening(ctx, sc); err != nil {
			return err
		}
		if now.Before(a.pausedUntil) {
			return nil
		}
	}
	return nil
}

// fileReport reports a flagged post and then calls for the admins in a public reply. held is true when
// the report was not filed (local cap, or a 429 or 403) and should be tried again later.
func (a *Agent) fileReport(ctx context.Context, now time.Time, t target, verdict, why string) (outcome string, held bool, err error) {
	if now.Before(a.reportsHeldUntil) {
		return "held: 429", true, nil
	}
	n, err := a.store.CountReportsSince(ctx, now.Add(-capWindow))
	if err != nil {
		return "", false, err
	}
	if n >= reportsPerDay {
		a.cfg.Logf("report cap reached (%d/%d): %s %s held", n, reportsPerDay, t.kind, t.id)
		return "held: daily cap", true, nil
	}

	reason, note := api.ContentReportReason(verdict), persona.ReportNote(why)
	if t.kind == targetThread {
		err = a.api.ReportThread(ctx, t.id, reason, note)
	} else {
		err = a.api.ReportReply(ctx, t.id, reason, note)
	}
	var se *eventer.StatusError
	if errors.As(err, &se) {
		switch se.Status {
		case http.StatusTooManyRequests:
			a.reportsHeldUntil = now.Add(pauseOnRateLimit)
			a.cfg.Logf("server refused report (429), reports held until %s: %s", a.reportsHeldUntil.Format(time.RFC3339), se.Body)
			return "held: 429", true, nil
		case http.StatusForbidden:
			a.pausedUntil = now.Add(pauseOnForbidden)
			a.cfg.Logf("server refused report (403), paused until %s: %s", a.pausedUntil.Format(time.RFC3339), se.Body)
			return "held: 403", true, nil
		}
		if se.Status >= 400 && se.Status < 500 {
			// 409 already reported, 404 deleted, 400 own post: nothing more to do about this post.
			a.cfg.Logf("report on %s %s refused (%d): %s", t.kind, t.id, se.Status, se.Body)
			return fmt.Sprintf("refused: %d", se.Status), false, nil
		}
	}
	if err != nil {
		return "", false, err
	}
	a.cfg.Logf("reported %s %s as %s: %s", t.kind, t.id, verdict, why)

	// The report already reached the admins; the public call is best effort.
	total, err := a.store.CountReportsSince(ctx, time.Time{})
	if err != nil {
		return "", false, err
	}
	call := persona.ReportCall(total)
	if _, err := a.api.PostReply(ctx, t.threadID, call); err != nil {
		a.cfg.Logf("report call in thread %s failed: %v", t.threadID, err)
		return "reported; call failed", false, nil
	}
	a.cfg.Logf("called for the admins in thread %s: %s", t.threadID, call)
	return "reported", false, nil
}

// flagged reports whether the bot judged a post to be reported. judged is false while it waits for a verdict.
func (a *Agent) flagged(ctx context.Context, kind, id string) (flagged, judged bool, err error) {
	verdict, ok, err := a.store.Screened(ctx, kind, id, a.live())
	return ok && verdict != store.VerdictNone, ok, err
}

// notificationTargets are the replies and mentions addressed to the bot that it may answer.
func notificationTargets(notifs []api.UserNotification, now time.Time) []target {
	var out []target
	for _, n := range notifs {
		if t, ok := notificationTarget(n); ok && now.Sub(n.CreatedAt) <= replyWindow && n.Actor != nil && !n.Actor.IsBot {
			out = append(out, t)
		}
	}
	return out
}

func notificationTarget(n api.UserNotification) (target, bool) {
	if n.Kind != api.THREADREPLY && n.Kind != api.MENTION {
		return target{}, false
	}
	t := target{kind: targetThread, id: n.ThreadId, threadID: n.ThreadId, content: n.Content}
	if n.ReplyId != nil {
		t.kind, t.id = targetReply, *n.ReplyId
	}
	return t, true
}

// threadTargets are the other users' threads on the event the bot is about to post on.
func threadTargets(threads []api.EventThread) []target {
	var out []target
	for _, t := range threads {
		if t.IsMine || (t.Author != nil && t.Author.IsBot) {
			continue
		}
		out = append(out, target{kind: targetThread, id: t.Id, threadID: t.Id, content: t.Content})
	}
	return out
}

// withoutFlagged drops the threads the bot flagged, so they never reach the post prompt.
func (a *Agent) withoutFlagged(ctx context.Context, threads []api.EventThread) ([]api.EventThread, error) {
	var out []api.EventThread
	for _, t := range threads {
		bad, _, err := a.flagged(ctx, targetThread, t.Id.String())
		if err != nil {
			return nil, err
		}
		if !bad {
			out = append(out, t)
		}
	}
	return out, nil
}
