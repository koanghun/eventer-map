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

// After the server refuses a post, stop drafting until the refusal can plausibly have cleared:
// 429 is the rolling 24h bot cap; 403 means the account is banned or misconfigured.
const (
	capWindow        = 24 * time.Hour
	serverThreadCap  = 20        // backend BotThreadDailyLimit
	pauseOnRateLimit = time.Hour // minimum; extended to when the oldest logged post leaves the window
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
	MaxPerDay        int           // cap on real posts in a rolling 24h window, capped at the server's 20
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

	judged           int       // LLM verdicts this tick
	chimeScan        int       // where the next chime-in scan starts among the cared-about events
	reportsHeldUntil time.Time // after the server refused a report with 429

	checked map[string]string // source URL -> day it was last read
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
	// on 429s, and a refused thread pauses replies too.
	cfg.MaxPerDay = min(cfg.MaxPerDay, serverThreadCap)
	cfg.MaxRepliesPerDay = min(cfg.MaxRepliesPerDay, serverReplyCap)
	return &Agent{cfg: cfg, api: apiClient, llm: llmClient, store: st, checked: map[string]string{}}
}

// Tick runs memory upkeep, proposes events from at most one source, and posts at most one
// "want to go" thread on an upcoming event the bot has not posted on yet.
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
	// Replies are independent of the daily thread post below; their failures are logged, not fatal.
	if err := a.respond(ctx, now); err != nil {
		a.cfg.Logf("replies failed: %v", err)
	}
	if now.Before(a.pausedUntil) {
		return nil // a reply was refused with 403
	}
	// Chiming in is independent of the thread post below; its failures are logged, not fatal.
	if err := a.chimeIn(ctx, now); err != nil {
		a.cfg.Logf("chime-in failed: %v", err)
	}
	if now.Before(a.pausedUntil) {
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
	tst, err := a.taste(ctx, now)
	if err != nil {
		return err
	}
	if n, err := a.store.CountAll(ctx, kindThreadPost); err != nil {
		return err
	} else if n%tastePickEvery == tastePickEvery-1 {
		if ordered, ok := tst.byTaste(events); ok {
			a.cfg.Logf("picking by taste")
			events = ordered
		}
	}
	ev, threads, err := a.pickEvent(ctx, events)
	if err != nil {
		return err
	}
	if ev == nil {
		a.cfg.Logf("no event to post on")
		return nil
	}
	if a.cfg.Patrol {
		if err := a.patrol(ctx, now, threadTargets(threads)); err != nil {
			return err
		}
		if now.Before(a.pausedUntil) {
			return nil // a report was refused with 403
		}
		if threads, err = a.withoutFlagged(ctx, threads); err != nil {
			return err
		}
	}

	text, err := a.draft(ctx, now, *ev, threads, tst)
	if err != nil {
		return fmt.Errorf("event %s: %w", *ev.Id, err)
	}

	action := store.Action{
		Kind: kindThreadPost, EventID: ev.Id.String(), EventTitle: deref(ev.Title), Artist: deref(ev.TopArtistName),
		Category: categoryOf(*ev), Content: text, DryRun: !a.cfg.Post, At: now,
	}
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

// pickEvent returns the first event in order without a post from the bot (local log or server isMine).
// The API lists events by attendance; on taste turns they come ordered by taste instead.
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

func (a *Agent) draft(ctx context.Context, now time.Time, ev api.EventSummary, threads []api.EventThread, tst taste) (string, error) {
	mem, err := a.memory(ctx, deref(ev.TopArtistName))
	if err != nil {
		return "", err
	}
	mem.Taste = tst.persona()
	return a.generate(ctx, persona.ThreadPostMessages(now.In(a.cfg.Location), ev, threads, mem), persona.MaxPostRunes)
}

// errNoValidDraft means the LLM answered but every draft failed validation (as opposed to the LLM being unreachable).
var errNoValidDraft = errors.New("no valid draft")

// generate asks the LLM for text and retries until it passes validation.
func (a *Agent) generate(ctx context.Context, msgs []llm.Message, maxRunes int) (string, error) {
	var lastErr error
	invalid := false
	for attempt := 1; attempt <= a.cfg.MaxAttempts; attempt++ {
		text, err := a.llm.Chat(ctx, msgs, 400, a.cfg.Temperature)
		invalid = false
		if err == nil {
			err = check.JapanesePost(text, maxRunes)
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
