package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"eventer-map-bot/internal/source"
	"eventer-map-bot/internal/store"
)

const (
	sourceURL = "https://example.com/schedule"
	venueID   = "44444444-4444-4444-4444-444444444444"
	artistID  = "55555555-5555-5555-5555-555555555555"
	schedule  = "SCHEDULE\n2026.12.20 夜明けのシグナル ワンマンライブ\n会場：渋谷WWW X\n出演：夜明けのシグナル / ゲストバンド\nOPEN 18:00 / START 18:30"
)

type fakeFetcher struct {
	pages map[string]string
	err   error
	calls int
}

func (f *fakeFetcher) Text(_ context.Context, u string) (string, error) {
	f.calls++
	return f.pages[u], f.err
}

// harvestWorld is a source page stating one event, and an LLM that extracts it plus an invented one.
func harvestWorld() (*fakeWorld, *fakeFetcher) {
	f := &fakeWorld{
		extract: `{"events":[
			{"title":"夜明けのシグナル ワンマンライブ","date":"2026-12-20","venue":"渋谷WWW X","artists":["夜明けのシグナル","ゲストバンド"],"open":"18:00","start":"18:30"},
			{"title":"夜明けのシグナル 追加公演","date":"2026-12-21","venue":"渋谷WWW X","artists":[]}
		]}`,
		venues:  []map[string]any{{"id": venueID, "officialName": "渋谷WWW X"}, {"id": "66666666-6666-6666-6666-666666666666", "officialName": "渋谷WWW"}},
		artists: []map[string]any{{"id": artistID, "officialName": "夜明けのシグナル"}},
	}
	return f, &fakeFetcher{pages: map[string]string{sourceURL: schedule}}
}

func newHarvestAgent(t *testing.T, f *fakeWorld, fetch *fakeFetcher, post bool, now *time.Time) (*Agent, *store.Store) {
	t.Helper()
	a, st := newAgent(t, f, post, 3, now)
	a.cfg.Sources = []source.Source{{URL: sourceURL, Category: "LIVE"}}
	a.cfg.Fetcher = fetch
	return a, st
}

func dec10() time.Time { return time.Date(2026, 12, 10, 10, 0, 0, 0, jst) }

func proposals(t *testing.T, st *store.Store) []store.Proposal {
	t.Helper()
	ps, err := st.Proposals(context.Background(), "2000-01-01")
	if err != nil {
		t.Fatal(err)
	}
	return ps
}

func TestHarvestProposesOnlyGroundedEventsOnce(t *testing.T) {
	f, fetch := harvestWorld()
	now := dec10()
	a, st := newHarvestAgent(t, f, fetch, true, &now)
	ctx := context.Background()
	if err := a.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	ps := proposals(t, st)
	if len(ps) != 1 {
		t.Fatalf("proposals = %d, want 1 (the invented one must be rejected)", len(ps))
	}
	p := ps[0]
	if p.Title != "夜明けのシグナル ワンマンライブ" || p.Date != "2026-12-20" || p.VenueID != venueID || p.Category != "LIVE" ||
		p.Open != "18:00" || p.Start != "18:30" || p.SourceURL != sourceURL || len(p.Artists) != 1 || p.Artists[0] != "夜明けのシグナル" {
		t.Fatalf("proposal = %+v", p)
	}
	if len(f.created) != 0 {
		t.Fatal("the bot called the event registration API")
	}

	// Same day: the source is not read again.
	if err := a.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if fetch.calls != 1 {
		t.Fatalf("fetched %d times on one day, want 1", fetch.calls)
	}

	// Next day, unchanged page: read, but not sent to the LLM again.
	now = now.Add(24 * time.Hour)
	if err := a.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if fetch.calls != 2 || f.extractCalls != 1 {
		t.Fatalf("fetch=%d extract=%d, want 2/1 for an unchanged page", fetch.calls, f.extractCalls)
	}

	// Page changed: the same event is not proposed twice.
	fetch.pages[sourceURL] = schedule + "\nNEWS 更新しました"
	now = now.Add(24 * time.Hour)
	if err := a.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if n := len(proposals(t, st)); n != 1 || f.extractCalls != 2 {
		t.Fatalf("proposals=%d extract=%d, want 1/2", n, f.extractCalls)
	}
}

func TestHarvestDryRunAlsoOnlyProposes(t *testing.T) {
	f, fetch := harvestWorld()
	now := dec10()
	a, st := newHarvestAgent(t, f, fetch, false, &now)
	if err := a.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(proposals(t, st)) != 1 || len(f.created) != 0 {
		t.Fatalf("proposals=%d created=%d, want 1/0", len(proposals(t, st)), len(f.created))
	}
}

func TestHarvestSkips(t *testing.T) {
	cases := map[string]func(f *fakeWorld){
		"unknown venue": func(f *fakeWorld) { f.venues = nil },
		"ambiguous venue": func(f *fakeWorld) {
			f.venues = append(f.venues, map[string]any{"id": "77777777-7777-7777-7777-777777777777", "officialName": "渋谷ＷＷＷ　Ｘ"})
		},
		"venue is part of a longer name on the page": func(f *fakeWorld) {
			f.extract = `{"events":[{"title":"夜明けのシグナル ワンマンライブ","date":"2026-12-20","venue":"渋谷WWW","artists":[]}]}`
		},
		"already on Eventer Map":  func(f *fakeWorld) { f.atVenue = []map[string]any{{"id": eventID, "title": "別の公演"}} },
		"extraction is not JSON":  func(f *fakeWorld) { f.extract = "すみません" },
		"nothing found in a page": func(f *fakeWorld) { f.extract = `{"events":[]}` },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			f, fetch := harvestWorld()
			mutate(f)
			now := dec10()
			a, st := newHarvestAgent(t, f, fetch, true, &now)
			if err := a.Tick(context.Background()); err != nil {
				t.Fatal(err)
			}
			if ps := proposals(t, st); len(ps) != 0 {
				t.Fatalf("proposed %+v", ps[0])
			}
		})
	}
}

func TestHarvestCandidatesPastTheCapAreProposedNextDay(t *testing.T) {
	f, fetch := harvestWorld()
	var page strings.Builder
	var events []string
	start := time.Date(2027, 1, 1, 0, 0, 0, 0, jst)
	for i := range maxCandidates + 1 {
		d := start.AddDate(0, 0, i)
		title := fmt.Sprintf("ライブ%02d", i)
		fmt.Fprintf(&page, "%s %s 会場：渋谷WWW X\n", d.Format("2006.01.02"), title)
		events = append(events, fmt.Sprintf(`{"title":%q,"date":%q,"venue":"渋谷WWW X","artists":[]}`, title, d.Format("2006-01-02")))
	}
	fetch.pages[sourceURL] = page.String()
	f.extract = `{"events":[` + strings.Join(events, ",") + `]}`
	now := dec10()
	a, st := newHarvestAgent(t, f, fetch, true, &now)
	ctx := context.Background()
	if err := a.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if n := len(proposals(t, st)); n != maxCandidates {
		t.Fatalf("proposals = %d after day 1, want %d", n, maxCandidates)
	}
	// The page hash was not saved, so the unchanged page is processed again the next day.
	now = now.Add(24 * time.Hour)
	if err := a.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if f.extractCalls != 2 {
		t.Fatalf("extract calls = %d, want the unfinished page re-read", f.extractCalls)
	}
}

func TestHarvestFailureDoesNotStopPosting(t *testing.T) {
	f, fetch := harvestWorld()
	fetch.err = errors.New("connection refused")
	now := dec10()
	a, _ := newHarvestAgent(t, f, fetch, true, &now)
	if err := a.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(f.posts) != 1 {
		t.Fatalf("posts = %d, want posting unaffected by a failing source", len(f.posts))
	}
}
