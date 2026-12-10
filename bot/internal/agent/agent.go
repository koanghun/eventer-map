// Package agent runs one decision cycle: code picks the action, the LLM only writes the text.
package agent

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	"eventer-map-bot/internal/api"
	"eventer-map-bot/internal/check"
	"eventer-map-bot/internal/eventer"
	"eventer-map-bot/internal/llm"
	"eventer-map-bot/internal/persona"
	"eventer-map-bot/internal/store"
)

const kindThreadPost = "thread_post"

// After the server refuses a post, stop drafting until the refusal can plausibly have cleared:
// 429 is the rolling 24h bot cap; 403 means the account is banned or misconfigured.
const (
	capWindow        = 24 * time.Hour
	pauseOnRateLimit = time.Hour // minimum; extended to when the oldest logged post leaves the window
	pauseOnForbidden = 24 * time.Hour
)

type Config struct {
	Post        bool          // false = dry run: generate and log, never publish
	MaxPerDay   int           // cap on real posts in a rolling 24h window
	LookAhead   time.Duration // how far ahead to look for events
	Categories  []api.EventCategory
	MaxAttempts int // regenerations when a draft fails validation
	Temperature float64
	Now         func() time.Time
	Logf        func(format string, args ...any)
}

type Agent struct {
	cfg         Config
	api         *eventer.Client
	llm         *llm.Client
	store       *store.Store
	pausedUntil time.Time
}

func New(cfg Config, apiClient *eventer.Client, llmClient *llm.Client, st *store.Store) *Agent {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Logf == nil {
		cfg.Logf = log.Printf
	}
	return &Agent{cfg: cfg, api: apiClient, llm: llmClient, store: st}
}

// Tick posts at most one "want to go" thread on an upcoming event the bot has not posted on yet.
func (a *Agent) Tick(ctx context.Context) error {
	now := a.cfg.Now()
	if now.Before(a.pausedUntil) {
		a.cfg.Logf("paused until %s after a server refusal", a.pausedUntil.Format(time.RFC3339))
		return nil
	}
	if a.cfg.Post {
		n, err := a.store.CountSince(ctx, kindThreadPost, now.Add(-capWindow))
		if err != nil {
			return err
		}
		if n >= a.cfg.MaxPerDay {
			a.cfg.Logf("daily cap reached (%d/%d), skipping", n, a.cfg.MaxPerDay)
			return nil
		}
	}

	// From tomorrow: a "want to go" post on tonight's show may land after it has ended.
	from := now.AddDate(0, 0, 1)
	events, err := a.api.UpcomingEvents(ctx, from, now.Add(a.cfg.LookAhead), a.cfg.Categories, 50)
	if err != nil {
		return err
	}
	ev, threads, err := a.pickEvent(ctx, events)
	if err != nil {
		return err
	}
	if ev == nil {
		a.cfg.Logf("no event to post on")
		return nil
	}

	text, err := a.draft(ctx, now, *ev, threads)
	if err != nil {
		return fmt.Errorf("event %s: %w", *ev.Id, err)
	}

	action := store.Action{Kind: kindThreadPost, EventID: ev.Id.String(), Content: text, DryRun: !a.cfg.Post, At: now}
	if a.cfg.Post {
		th, err := a.api.PostThread(ctx, *ev.Id, text)
		var se *eventer.StatusError
		if errors.As(err, &se) && (se.Status == http.StatusTooManyRequests || se.Status == http.StatusForbidden) {
			until, err := a.refusalPause(ctx, now, se.Status)
			if err != nil {
				return err
			}
			a.pausedUntil = until
			a.cfg.Logf("server refused post (%d), paused until %s: %s", se.Status, until.Format(time.RFC3339), se.Body)
			return nil
		}
		if err != nil {
			return err
		}
		action.ThreadID = th.Id.String()
		a.cfg.Logf("posted thread %s on %q: %s", th.Id, deref(ev.Title), text)
	} else {
		a.cfg.Logf("[dry-run] %q (%s): %s", deref(ev.Title), deref(ev.Date), text)
	}
	return a.store.Record(ctx, action)
}

// refusalPause returns when to try posting again after a 403 or 429.
// For 429 it waits until the oldest post in the local log leaves the server's rolling window,
// so the bot does not draft every hour only to be refused again.
func (a *Agent) refusalPause(ctx context.Context, now time.Time, status int) (time.Time, error) {
	if status == http.StatusForbidden {
		return now.Add(pauseOnForbidden), nil
	}
	until := now.Add(pauseOnRateLimit)
	oldest, ok, err := a.store.OldestSince(ctx, kindThreadPost, now.Add(-capWindow))
	if err != nil {
		return time.Time{}, err
	}
	if ok && oldest.Add(capWindow).After(until) {
		until = oldest.Add(capWindow)
	}
	return until, nil
}

// pickEvent returns the most-attended event without a post from the bot (local log or server isMine).
func (a *Agent) pickEvent(ctx context.Context, events []api.EventSummary) (*api.EventSummary, []api.EventThread, error) {
	for i := range events {
		ev := &events[i]
		if ev.Id == nil || ev.Title == nil {
			continue
		}
		posted, err := a.store.PostedEvent(ctx, kindThreadPost, ev.Id.String())
		if err != nil {
			return nil, nil, err
		}
		if posted {
			continue
		}
		// 50 is the API maximum; the bot's own post can sit low in the recommend-ordered list.
		threads, err := a.api.Threads(ctx, *ev.Id, 50)
		if err != nil {
			return nil, nil, err
		}
		if hasMine(threads) {
			continue
		}
		return ev, threads, nil
	}
	return nil, nil, nil
}

func (a *Agent) draft(ctx context.Context, now time.Time, ev api.EventSummary, threads []api.EventThread) (string, error) {
	msgs := persona.ThreadPostMessages(now, ev, threads)
	var lastErr error
	for attempt := 1; attempt <= a.cfg.MaxAttempts; attempt++ {
		text, err := a.llm.Chat(ctx, msgs, 300, a.cfg.Temperature)
		if err == nil {
			err = check.JapanesePost(text, persona.MaxPostRunes)
		}
		if err == nil {
			return text, nil
		}
		a.cfg.Logf("draft %d/%d rejected: %v", attempt, a.cfg.MaxAttempts, err)
		lastErr = err
	}
	return "", fmt.Errorf("no valid draft: %w", lastErr)
}

func hasMine(threads []api.EventThread) bool {
	for _, t := range threads {
		if t.IsMine {
			return true
		}
	}
	return false
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
