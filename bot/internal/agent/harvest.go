package agent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"eventer-map-bot/internal/harvest"
	"eventer-map-bot/internal/source"
	"eventer-map-bot/internal/store"
)

const (
	maxCandidates      = 30 // per page; beyond it the page is read again the next day
	extractMaxTokens   = 3000
	extractTemperature = 0.2
)

// Fetcher reads a source page as text. source.Fetcher is the real one.
type Fetcher interface {
	Text(ctx context.Context, url string) (string, error)
}

// harvestOnce reads at most one source that has not been read today and saves the events it
// states as proposals for a person to register. The server refuses event registration by bots,
// so nothing here writes to Eventer Map. A proposal needs its title, date and venue found in the
// page (harvest.Ground) and a venue that maps to exactly one registered venue.
func (a *Agent) harvestOnce(ctx context.Context, now time.Time) error {
	if len(a.cfg.Sources) == 0 {
		return nil
	}
	src, prev, err := a.nextSource(ctx, now)
	if err != nil || src == nil {
		return err
	}
	// Mark first: a failing page is retried tomorrow, not every tick.
	a.checked[src.URL] = a.day(now)
	if err := a.store.PutSourceState(ctx, src.URL, store.SourceCheck{Day: a.day(now), ContentHash: prev.ContentHash}); err != nil {
		return err
	}

	page, err := a.cfg.Fetcher.Text(ctx, src.URL)
	if err != nil {
		return fmt.Errorf("source %s: %w", src.URL, err)
	}
	sum := sha256.Sum256([]byte(page))
	hash := hex.EncodeToString(sum[:])
	if hash == prev.ContentHash {
		a.cfg.Logf("source %s unchanged", src.URL)
		return nil
	}

	out, err := a.llm.ChatJSON(ctx, harvest.ExtractMessages(now, src.URL, page), extractMaxTokens, extractTemperature)
	if err != nil {
		return fmt.Errorf("source %s: extract: %w", src.URL, err)
	}
	cands, err := harvest.Parse(out)
	if err != nil {
		return fmt.Errorf("source %s: %w", src.URL, err)
	}
	a.cfg.Logf("source %s: %d candidate(s)", src.URL, len(cands))
	// Past the cap the old hash is kept, so the page is processed again tomorrow; candidates
	// proposed today are then skipped by their key.
	unfinished := len(cands) > maxCandidates
	if unfinished {
		cands = cands[:maxCandidates]
	}
	for _, c := range cands {
		if err := a.propose(ctx, now, *src, page, c); err != nil {
			return err // keeps the old hash, so the page is retried tomorrow
		}
	}
	if unfinished {
		return nil
	}
	return a.store.PutSourceState(ctx, src.URL, store.SourceCheck{Day: a.day(now), ContentHash: hash})
}

func (a *Agent) nextSource(ctx context.Context, now time.Time) (*source.Source, store.SourceCheck, error) {
	day := a.day(now)
	for i := range a.cfg.Sources {
		src := &a.cfg.Sources[i]
		if a.checked[src.URL] == day {
			continue
		}
		st, ok, err := a.store.SourceState(ctx, src.URL)
		if err != nil {
			return nil, store.SourceCheck{}, err
		}
		if ok && st.Day == day {
			a.checked[src.URL] = day
			continue
		}
		return src, st, nil
	}
	return nil, store.SourceCheck{}, nil
}

// propose verifies one candidate and saves it unless it is already proposed or already on Eventer Map.
func (a *Agent) propose(ctx context.Context, now time.Time, src source.Source, page string, c harvest.Candidate) error {
	f, err := harvest.Ground(c, page, src.Venue, now)
	if err != nil {
		a.cfg.Logf("skip %q: %v", c.Title, err)
		return nil
	}
	venueID, err := a.venueID(ctx, f.Venue, f.Entry)
	if err != nil {
		a.cfg.Logf("skip %q: %v", f.Title, err)
		return nil
	}
	key := proposalKey(f, venueID)
	if done, err := a.store.HasProposal(ctx, key); err != nil || done {
		return err
	}
	existing, err := a.api.EventsAt(ctx, venueID, f.Date)
	if err != nil {
		return err
	}
	if len(existing) > 0 {
		a.cfg.Logf("skip %q: %s already has an event on %s", f.Title, f.Venue, f.Date.Format("2006-01-02"))
		return nil
	}
	artists, err := a.linkedArtists(ctx, f.Artists)
	if err != nil {
		return err
	}
	p := store.Proposal{
		Key: key, Title: f.Title, Date: f.Date.Format("2006-01-02"), Venue: f.Venue, VenueID: venueID.String(),
		Artists: artists, Open: f.Open, Start: f.Start, Category: src.Category, SourceURL: src.URL, At: now,
	}
	if err := a.store.PutProposal(ctx, p); err != nil {
		return err
	}
	a.cfg.Logf("proposed %q %s @ %s artists=%v open=%q start=%q source=%s", p.Title, p.Date, p.Venue, p.Artists, p.Open, p.Start, p.SourceURL)
	return nil
}

// venueID resolves a venue name to exactly one existing venue with the same official or English name.
// It refuses when a longer registered name containing it is written in the entry: the page then
// names that venue ("渋谷WWW X") and the candidate is only part of it ("渋谷WWW").
func (a *Agent) venueID(ctx context.Context, name, entry string) (openapi_types.UUID, error) {
	vs, err := a.api.Venues(ctx, name)
	if err != nil {
		return openapi_types.UUID{}, err
	}
	n := harvest.Normalize(name)
	var found []openapi_types.UUID
	for _, v := range vs {
		for _, vn := range []string{deref(v.OfficialName), deref(v.EnglishName)} {
			if l := harvest.Normalize(vn); len(l) > len(n) && strings.Contains(l, n) && strings.Contains(entry, l) {
				return openapi_types.UUID{}, fmt.Errorf("venue %q is part of %q written on the page", name, vn)
			}
		}
		if v.Id != nil && (harvest.SameName(deref(v.OfficialName), name) || harvest.SameName(deref(v.EnglishName), name)) {
			found = append(found, *v.Id)
		}
	}
	if len(found) != 1 {
		return openapi_types.UUID{}, fmt.Errorf("venue %q matches %d registered venues", name, len(found))
	}
	return found[0], nil
}

// linkedArtists keeps the names that match exactly one approved artist, so the reviewer can link them.
func (a *Agent) linkedArtists(ctx context.Context, names []string) ([]string, error) {
	var out []string
	for _, name := range names {
		as, err := a.api.ApprovedArtists(ctx, name)
		if err != nil {
			return nil, err
		}
		n := 0
		for _, ar := range as {
			if ar.Id != nil && harvest.SameName(deref(ar.OfficialName), name) {
				n++
			}
		}
		if n == 1 {
			out = append(out, name)
		} else {
			a.cfg.Logf("artist %q not linked: %d exact matches", name, n)
		}
	}
	return out, nil
}

// proposalKey identifies an event so the same one is never proposed twice.
func proposalKey(f harvest.Fact, venueID openapi_types.UUID) string {
	return strings.Join([]string{f.Date.Format("2006-01-02"), venueID.String(), harvest.Normalize(f.Title)}, "|")
}
