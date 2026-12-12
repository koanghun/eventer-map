package agent

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"eventer-map-bot/internal/api"
	"eventer-map-bot/internal/eventer"
	"eventer-map-bot/internal/persona"
	"eventer-map-bot/internal/store"
)

// Chiming in: イベマちゃん replies unasked to fresh threads on the event she is staying at.
// Code picks the thread; the LLM only writes the reply.
const (
	chimesPerDay   = 5              // unasked replies per rolling 24h, apart from the asked ones
	chimeThreadAge = 48 * time.Hour // older threads are left alone
)

// chimeIn replies to at most one fresh thread by another user on ev.
func (a *Agent) chimeIn(ctx context.Context, now time.Time, ev api.EventSummary) error {
	if !a.api.HasCredentials() {
		return nil // replies need the bot account
	}
	n, err := a.store.CountChimesSince(ctx, now.Add(-capWindow), !a.cfg.Post)
	if err != nil || n >= chimesPerDay {
		return err
	}
	th, err := a.chimeTarget(ctx, now, ev)
	if err != nil || th == nil {
		return err
	}
	return a.chime(ctx, now, ev, *th)
}

// chimeTarget returns the oldest fresh thread on ev by another person that the bot may chime in on.
func (a *Agent) chimeTarget(ctx context.Context, now time.Time, ev api.EventSummary) (*api.EventThread, error) {
	threads, err := a.api.Threads(ctx, *ev.Id, 50)
	if err != nil {
		return nil, err
	}
	var fresh []api.EventThread
	for _, t := range threads {
		if t.IsMine || t.Author == nil || t.Author.IsBot || now.Sub(t.CreatedAt) > chimeThreadAge || triage(t.Content) != "" {
			continue
		}
		fresh = append(fresh, t)
	}
	// The list is recommend-ordered; answer the thread that has waited longest.
	slices.SortStableFunc(fresh, func(x, y api.EventThread) int { return x.CreatedAt.Compare(y.CreatedAt) })
	if a.cfg.Patrol {
		if err := a.patrol(ctx, now, threadTargets(fresh)); err != nil {
			return nil, err
		}
	}
	dryRun := !a.cfg.Post
	for _, t := range fresh {
		if done, err := a.store.Chimed(ctx, t.Id.String(), dryRun); err != nil || done {
			if err != nil {
				return nil, err
			}
			continue
		}
		if a.cfg.Patrol {
			bad, judged, err := a.flagged(ctx, targetThread, t.Id.String())
			if err != nil {
				return nil, err
			}
			if bad || !judged {
				continue
			}
		}
		if a.cfg.Post {
			toUser, err := a.store.CountRepliesTo(ctx, kindThreadReply, t.Author.Id.String(), now.Add(-capWindow))
			if err != nil {
				return nil, err
			}
			if toUser >= repliesToUserPerDay {
				continue
			}
		}
		replies, err := a.api.Replies(ctx, t.Id, repliesToRead)
		if err != nil {
			return nil, err
		}
		if hasMyReply(replies) {
			continue // already talking there
		}
		return &t, nil
	}
	return nil, nil
}

// chime drafts and (unless dry run) posts a reply to a thread nobody asked the bot into.
func (a *Agent) chime(ctx context.Context, now time.Time, ev api.EventSummary, t api.EventThread) error {
	user := t.Author.Id.String()
	var rel persona.Relation
	var err error
	if rel.Notes, err = a.store.UserNotes(ctx, user); err != nil {
		return err
	}
	if rel.Past, err = a.store.ExchangesWith(ctx, kindThreadReply, user, exchangesInPrompt); err != nil {
		return err
	}
	target := persona.Turn{Speaker: t.Author.DisplayName, Content: t.Content}
	l := a.languageOf(t.Content)
	msgs := persona.ReplyMessages(now.In(a.cfg.Location), l, deref(ev.Title), nil, nil, target, rel, a.where)
	text, err := a.generateReply(ctx, msgs, l, deref(ev.Title), target)
	if errors.Is(err, errNoValidDraft) {
		a.cfg.Logf("chime-in skipped (no valid draft): thread %s", t.Id)
		return nil
	}
	if err != nil {
		return err
	}

	action := store.Action{
		Kind: kindThreadReply, EventID: ev.Id.String(), EventTitle: deref(ev.Title), TargetUser: user,
		UserSaid: t.Content, Chimed: t.Id.String(), Content: text, DryRun: !a.cfg.Post, At: now,
	}
	if !a.cfg.Post {
		a.cfg.Logf("[dry-run] chime in on thread %s by %q: %s", t.Id, t.Author.DisplayName, text)
		return a.store.Record(ctx, action)
	}
	r, err := a.api.PostReply(ctx, t.Id, text)
	var se *eventer.StatusError
	if errors.As(err, &se) {
		switch se.Status {
		case http.StatusForbidden:
			a.pauseAfterForbidden(now, "chime-in", se)
			return nil
		case http.StatusTooManyRequests, http.StatusNotFound:
			a.cfg.Logf("chime-in on thread %s refused (%d): %s", t.Id, se.Status, se.Body)
			return nil
		}
	}
	if err != nil {
		return err
	}
	action.ThreadID = r.Id.String()
	a.cfg.Logf("chimed in on thread %s by %q: %s", t.Id, t.Author.DisplayName, text)
	return a.store.Record(ctx, action)
}

func hasMyReply(replies []api.EventThreadReply) bool {
	for _, r := range replies {
		if r.IsMine {
			return true
		}
	}
	return false
}
