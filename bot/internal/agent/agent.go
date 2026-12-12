// Package agent runs one decision cycle: code picks the action, the LLM only writes the text.
package agent

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/google/uuid"

	"eventer-map-bot/internal/api"
	"eventer-map-bot/internal/check"
	"eventer-map-bot/internal/eventer"
	"eventer-map-bot/internal/llm"
	"eventer-map-bot/internal/persona"
	"eventer-map-bot/internal/source"
	"eventer-map-bot/internal/store"
)

const kindThreadPost = "thread_post"

// After the server refuses a write, hold back until the refusal can plausibly have cleared:
// 429 is a rolling 24h bot cap; 403 means the account is banned or misconfigured.
const (
	capWindow        = 24 * time.Hour
	pauseOnRateLimit = time.Hour
	pauseOnForbidden = 24 * time.Hour
)

// Memory: what goes into each prompt and how often it is condensed.
const (
	diaryInPrompt      = 3                  // newest diary entries shown when posting
	relatedInPrompt    = 3                  // earlier posts about the same artist
	recentInPrompt     = 5                  // latest posts, to avoid repeating phrasing
	memoryWindow       = 7 * 24 * time.Hour // posts whose recommends are refreshed and diaries backfilled
	reflectionEvery    = 7 * 24 * time.Hour // how often a new reflection is written
	reflectionMinPosts = 3                  // posts with known recommends needed to reflect
)

// jst is イベマちゃん's day boundary for diaries; Japan has no DST.
var jst = time.FixedZone("JST", 9*60*60)

type Config struct {
	Post             bool          // false = dry run: generate and log, never publish
	LookAhead        time.Duration // how far ahead to look for events
	Categories       []api.EventCategory
	MaxAttempts      int // regenerations when a draft fails validation
	MaxRepliesPerDay int // cap on real replies in a rolling 24h window; 0 turns replies off, capped at the server's 100
	Temperature      float64
	Now              func() time.Time
	Logf             func(format string, args ...any)
	Location         *time.Location // day boundary for diaries; default JST

	Patrol bool // judge other users' posts the bot reads, and skip the flagged ones
	Report bool // with Post, report flagged posts and call for the admins; otherwise only log them

	Sources []source.Source // pages to propose events from; empty disables it
	Fetcher Fetcher         // default source.NewFetcher()
}

type Agent struct {
	cfg         Config
	api         *eventer.Client
	llm         *llm.Client
	store       *store.Store
	pausedUntil time.Time
	maintained  string // day of the last successful memory upkeep
	me          string // the bot's display name, fetched once for reply triage

	stuckSince       time.Time           // first failure in a row at the current event
	judged           int                 // LLM verdicts this tick
	where            persona.Whereabouts // her place on the map this tick
	reportsHeldUntil time.Time           // after the server refused a report with 429

	checked map[string]string // source URL -> day it was last read

	heartbeatEvery time.Duration
}

func New(cfg Config, apiClient *eventer.Client, llmClient *llm.Client, st *store.Store) *Agent {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Logf == nil {
		cfg.Logf = log.Printf
	}
	if cfg.Location == nil {
		cfg.Location = jst
	}
	if cfg.Fetcher == nil {
		cfg.Fetcher = source.NewFetcher()
	}
	// The server refuses more than this per 24h; a higher local cap would only burn notifications
	// on 429s.
	cfg.MaxRepliesPerDay = min(cfg.MaxRepliesPerDay, serverReplyCap)
	return &Agent{cfg: cfg, api: apiClient, llm: llmClient, store: st, checked: map[string]string{}, heartbeatEvery: heartbeatEvery}
}

// Tick runs memory upkeep, proposes events from at most one source, answers people, and then moves
// イベマちゃん along her round of events (see travel).
func (a *Agent) Tick(ctx context.Context) error {
	now := a.cfg.Now()
	a.judged = 0
	// Memory upkeep must not stop posting; a failed day is retried on the next tick.
	if day := a.day(now); a.maintained != day {
		if err := a.maintain(ctx, now); err != nil {
			a.cfg.Logf("memory upkeep failed: %v", err)
		} else {
			a.maintained = day
		}
	}
	// Proposals are independent of posting; their failures are logged, not fatal.
	if err := a.harvestOnce(ctx, now); err != nil {
		a.cfg.Logf("event proposals failed: %v", err)
	}
	if now.Before(a.pausedUntil) {
		a.cfg.Logf("posting paused until %s after a server refusal", a.pausedUntil.Format(time.RFC3339))
		return nil
	}
	loc, locErr := a.api.MascotLocation(ctx)
	if locErr != nil {
		a.cfg.Logf("reading the map location failed: %v", locErr)
	}
	a.where = whereabouts(now, loc)
	// Replies are independent of the trip below; their failures are logged, not fatal.
	if err := a.respond(ctx, now); err != nil {
		a.cfg.Logf("replies failed: %v", err)
	}
	if now.Before(a.pausedUntil) {
		return nil // a reply was refused with 403
	}
	if !a.cfg.Post {
		return a.rehearse(ctx, now)
	}
	if locErr != nil {
		return locErr
	}
	return a.travel(ctx, now, loc)
}

func (a *Agent) draft(ctx context.Context, now time.Time, ev api.EventSummary, threads []api.EventThread, tst taste, cheered bool) (string, error) {
	mem, err := a.memory(ctx, deref(ev.TopArtistName))
	if err != nil {
		return "", err
	}
	mem.Taste = tst.persona()
	return a.generate(ctx, persona.ThreadPostMessages(now.In(a.cfg.Location), ev, threads, mem, cheered), persona.MaxPostRunes)
}

// errNoValidDraft means the LLM answered but every draft failed validation (as opposed to the LLM being unreachable).
var errNoValidDraft = errors.New("no valid draft")

// generate asks the LLM for Japanese text and retries until it passes validation.
func (a *Agent) generate(ctx context.Context, msgs []llm.Message, maxRunes int) (string, error) {
	return a.generateValid(ctx, msgs, func(text string) error { return check.JapanesePost(text, maxRunes) })
}

func (a *Agent) generateValid(ctx context.Context, msgs []llm.Message, validate func(string) error) (string, error) {
	var lastErr error
	invalid := false
	for attempt := 1; attempt <= a.cfg.MaxAttempts; attempt++ {
		text, err := a.llm.Chat(ctx, msgs, 400, a.cfg.Temperature)
		invalid = false
		if err == nil {
			err = validate(text)
			invalid = err != nil
		}
		if err == nil {
			return text, nil
		}
		a.cfg.Logf("draft %d/%d rejected: %v", attempt, a.cfg.MaxAttempts, err)
		lastErr = err
	}
	if invalid {
		return "", fmt.Errorf("%w: %w", errNoValidDraft, lastErr)
	}
	return "", fmt.Errorf("draft failed: %w", lastErr)
}

func (a *Agent) memory(ctx context.Context, artist string) (persona.Memory, error) {
	var m persona.Memory
	var err error
	if m.Diary, err = a.store.RecentDiary(ctx, diaryInPrompt); err != nil {
		return m, err
	}
	r, ok, err := a.store.LatestReflection(ctx)
	if err != nil {
		return m, err
	}
	if ok {
		m.Reflection = r.Content
	}
	if m.Related, err = a.store.PostsAbout(ctx, kindThreadPost, artist, relatedInPrompt); err != nil {
		return m, err
	}
	recent, err := a.store.RecentPosts(ctx, kindThreadPost, recentInPrompt)
	if err != nil {
		return m, err
	}
	for _, p := range recent {
		if !containsThread(m.Related, p.ThreadID) {
			m.Recent = append(m.Recent, p)
		}
	}
	return m, nil
}

// maintain condenses the action log into memory: recommend counts, missing diaries, and a periodic reflection.
func (a *Agent) maintain(ctx context.Context, now time.Time) error {
	posts, err := a.store.PostsBetween(ctx, kindThreadPost, now.Add(-memoryWindow), now.Add(time.Second))
	if err != nil {
		return err
	}
	if err := a.refreshReactions(ctx, posts); err != nil {
		return err
	}
	if err := a.summarizeNotes(ctx, now); err != nil {
		return err
	}
	if err := a.writeDiaries(ctx, now); err != nil {
		return err
	}
	return a.reflect(ctx, now)
}

// refreshReactions reads each post's recommend count from its event's thread list and counts the
// people who replied to it. The list is recommend-ordered and capped at 50, so on busy events a
// low-rated post may stay unrated; reflections then lean on the posts that did well.
func (a *Agent) refreshReactions(ctx context.Context, posts []store.Post) error {
	for _, p := range posts {
		id, err := uuid.Parse(p.ThreadID)
		if err != nil {
			continue
		}
		replies, err := a.api.Replies(ctx, id, repliesToRead)
		var se *eventer.StatusError
		if errors.As(err, &se) && se.Status == http.StatusNotFound {
			continue // the thread was deleted
		}
		if err != nil {
			return err
		}
		if err := a.store.SetRepliers(ctx, p.ThreadID, countRepliers(replies)); err != nil {
			return err
		}
	}
	byEvent := map[string][]store.Post{}
	for _, p := range posts {
		if p.ThreadID != "" {
			byEvent[p.EventID] = append(byEvent[p.EventID], p)
		}
	}
	for eventID, ps := range byEvent {
		id, err := uuid.Parse(eventID)
		if err != nil {
			continue
		}
		threads, err := a.api.Threads(ctx, id, 50)
		if err != nil {
			return err
		}
		for _, t := range threads {
			if containsThread(ps, t.Id.String()) {
				if err := a.store.SetRecommends(ctx, t.Id.String(), t.RecommendCount); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// writeDiaries writes one entry for each past day in the window that had posts and has no diary yet.
func (a *Agent) writeDiaries(ctx context.Context, now time.Time) error {
	local := now.In(a.cfg.Location)
	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, a.cfg.Location)
	for d := int(memoryWindow / (24 * time.Hour)); d >= 1; d-- {
		start := today.AddDate(0, 0, -d)
		day := start.Format("2006-01-02")
		has, err := a.store.HasDiary(ctx, day)
		if err != nil {
			return err
		}
		if has {
			continue
		}
		posts, err := a.store.PostsBetween(ctx, kindThreadPost, start, start.AddDate(0, 0, 1))
		if err != nil {
			return err
		}
		if len(posts) == 0 {
			continue
		}
		text, err := a.generate(ctx, persona.DiaryMessages(local, day, posts), persona.MaxDiaryRunes)
		if err != nil {
			// Skip the day so one bad day cannot block the rest; it is retried at the next upkeep.
			a.cfg.Logf("diary %s skipped: %v", day, err)
			continue
		}
		if err := a.store.PutDiary(ctx, store.DiaryEntry{Day: day, Content: text}, now); err != nil {
			return err
		}
		a.cfg.Logf("diary %s: %s", day, text)
	}
	return nil
}

// reflect writes a new reflection when the last one is old and enough posts have known recommend counts.
func (a *Agent) reflect(ctx context.Context, now time.Time) error {
	last, ok, err := a.store.LatestReflection(ctx)
	if err != nil {
		return err
	}
	if ok && now.Sub(last.At) < reflectionEvery {
		return nil
	}
	posts, err := a.store.PostsBetween(ctx, kindThreadPost, now.Add(-memoryWindow), now.Add(time.Second))
	if err != nil {
		return err
	}
	var rated []store.Post
	for _, p := range posts {
		if p.Recommends != nil {
			rated = append(rated, p)
		}
	}
	if len(rated) < reflectionMinPosts {
		return nil
	}
	text, err := a.generate(ctx, persona.ReflectionMessages(now.In(a.cfg.Location), rated), persona.MaxReflectionRunes)
	if err != nil {
		return fmt.Errorf("reflection: %w", err)
	}
	if err := a.store.PutReflection(ctx, text, now); err != nil {
		return err
	}
	a.cfg.Logf("reflection: %s", text)
	return nil
}

func (a *Agent) day(now time.Time) string { return now.In(a.cfg.Location).Format("2006-01-02") }

func containsThread(posts []store.Post, threadID string) bool {
	for _, p := range posts {
		if threadID != "" && p.ThreadID == threadID {
			return true
		}
	}
	return false
}

func hasMine(threads []api.EventThread) bool {
	for _, t := range threads {
		if t.IsMine {
			return true
		}
	}
	return false
}

func categoryOf(ev api.EventSummary) string {
	if ev.Category == nil {
		return ""
	}
	return string(*ev.Category)
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
