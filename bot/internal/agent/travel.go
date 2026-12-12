package agent

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"

	"eventer-map-bot/internal/api"
	"eventer-map-bot/internal/eventer"
	"eventer-map-bot/internal/persona"
	"eventer-map-bot/internal/store"
)

// minStay mirrors the backend's MascotMinStay: leaving earlier is refused with 409.
const minStay = time.Hour

// maxStuck is how long failures may keep her at one event before she moves on without a thread. It is
// long enough to sit out an LLM restart, and short enough that one bad event cannot end the round.
const maxStuck = 3 * time.Hour

// travel is イベマちゃん's round on the map: on the road she only answers people (see respond); at an event
// she chimes in on its threads and writes one of her own, and after minStay she sets out for the next.
// The server times the trips and accepts her threads only where she has arrived.
func (a *Agent) travel(ctx context.Context, now time.Time, loc *api.MascotLocation) error {
	if loc == nil {
		return a.depart(ctx, now)
	}
	if now.Before(loc.ArrivesAt) {
		a.cfg.Logf("on the road until %s", loc.ArrivesAt.Format(time.RFC3339))
		return nil
	}
	if loc.Event != nil {
		if err := a.stayAt(ctx, now, loc.Event.Id); err != nil {
			if a.stuckSince.IsZero() {
				a.stuckSince = now
			}
			if now.Sub(a.stuckSince) < maxStuck {
				return err // retried on the next tick
			}
			a.cfg.Logf("giving up on %q: %v", loc.Event.Title, err)
		} else {
			a.stuckSince = time.Time{}
		}
		if now.Before(a.pausedUntil) {
			return nil
		}
	}
	if now.Before(loc.ArrivesAt.Add(minStay)) {
		return nil
	}
	if loc.Event != nil {
		// Remembered even if nothing could be written there, or she would keep coming back to it.
		if err := a.store.PutVisited(ctx, loc.Event.Id.String(), now); err != nil {
			return err
		}
	}
	return a.depart(ctx, now)
}

func (a *Agent) stayAt(ctx context.Context, now time.Time, id uuid.UUID) error {
	ev, err := a.api.Event(ctx, id)
	if err != nil {
		return err
	}
	return a.stay(ctx, now, *ev)
}

// rehearse is the dry-run round: it picks the next event and drafts what she would write there,
// without waiting for a trip and without touching her place on the public map.
func (a *Agent) rehearse(ctx context.Context, now time.Time) error {
	events, err := a.destinations(ctx, now)
	if err != nil {
		return err
	}
	for _, ev := range events {
		isNew, err := a.isNew(ctx, ev)
		if err != nil {
			return err
		}
		if isNew {
			a.cfg.Logf("[dry-run] would go to %q", deref(ev.Title))
			a.where = persona.Whereabouts{EventTitle: deref(ev.Title), Arrived: true}
			return a.stay(ctx, now, ev)
		}
	}
	a.cfg.Logf("no event to go to")
	return nil
}

// stay chimes in on the event's fresh threads and posts the bot's own thread if it has none there yet.
func (a *Agent) stay(ctx context.Context, now time.Time, ev api.EventSummary) error {
	// Chiming in is independent of the thread post below; its failures are logged, not fatal.
	if err := a.chimeIn(ctx, now, ev); err != nil {
		a.cfg.Logf("chime-in failed: %v", err)
	}
	if now.Before(a.pausedUntil) {
		return nil
	}
	return a.postThread(ctx, now, ev)
}

// postThread writes the bot's one "want to go" thread on ev, cheering for it first if she likes it.
func (a *Agent) postThread(ctx context.Context, now time.Time, ev api.EventSummary) error {
	// "Want to go" reads wrong once the show has started, e.g. when the bot was off on arrival.
	if started(ev, now) {
		return nil
	}
	threads, posted, err := a.ownThread(ctx, ev)
	if err != nil || posted {
		return err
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
	tst, err := a.taste(ctx, now)
	if err != nil {
		return err
	}
	text, err := a.draft(ctx, now, ev, threads, tst, a.cheer(ctx, ev, tst))
	if errors.Is(err, errNoValidDraft) {
		a.cfg.Logf("thread on %q skipped: %v", deref(ev.Title), err)
		return nil
	}
	if err != nil {
		return err
	}

	action := store.Action{
		Kind: kindThreadPost, EventID: ev.Id.String(), EventTitle: deref(ev.Title), Artist: deref(ev.TopArtistName),
		Category: categoryOf(ev), Content: text, DryRun: !a.cfg.Post, At: now,
	}
	if !a.cfg.Post {
		a.cfg.Logf("[dry-run] %q (%s): %s", deref(ev.Title), deref(ev.Date), text)
		return a.store.Record(ctx, action)
	}
	th, err := a.api.PostThread(ctx, *ev.Id, text)
	var se *eventer.StatusError
	if errors.As(err, &se) {
		switch se.Status {
		case http.StatusForbidden:
			a.pauseAfterForbidden(now, "thread", se)
			return nil
		case http.StatusConflict, http.StatusTooManyRequests, http.StatusNotFound:
			// Not there yet, already posted in this stay, or the event is gone: nothing more to write here.
			a.cfg.Logf("server refused thread (%d): %s", se.Status, se.Body)
			return nil
		}
	}
	if err != nil {
		return err
	}
	action.ThreadID = th.Id.String()
	a.cfg.Logf("posted thread %s on %q: %s", th.Id, deref(ev.Title), text)
	return a.store.Record(ctx, action)
}

// depart sets out for the first new destination the server will send her to.
func (a *Agent) depart(ctx context.Context, now time.Time) error {
	events, err := a.destinations(ctx, now)
	if err != nil {
		return err
	}
	for _, ev := range events {
		if isNew, err := a.isNew(ctx, ev); err != nil {
			return err
		} else if !isNew {
			continue
		}
		loc, err := a.api.Depart(ctx, *ev.Id)
		var se *eventer.StatusError
		if errors.As(err, &se) {
			switch se.Status {
			case http.StatusBadRequest, http.StatusNotFound:
				a.cfg.Logf("cannot go to %q (%d): %s", deref(ev.Title), se.Status, se.Body)
				continue
			case http.StatusConflict:
				a.cfg.Logf("cannot leave yet: %s", se.Body)
				return nil
			case http.StatusForbidden:
				a.pauseAfterForbidden(now, "departure", se)
				return nil
			}
		}
		if err != nil {
			return err
		}
		a.stuckSince = time.Time{}
		a.cfg.Logf("left for %q, arriving %s", deref(ev.Title), loc.ArrivesAt.Format(time.RFC3339))
		return nil
	}
	a.cfg.Logf("no event to go to")
	return nil
}

// destinations lists events that have not started yet, most attended first; every third time they are
// ordered by taste instead.
func (a *Agent) destinations(ctx context.Context, now time.Time) ([]api.EventSummary, error) {
	// From tomorrow, as the trip takes up to 8 hours. The list still holds shows already running
	// (several days long, or boosted with ultra oranges), where there is nothing left to look forward to.
	events, err := a.api.UpcomingEvents(ctx, now.AddDate(0, 0, 1), now.Add(a.cfg.LookAhead), a.cfg.Categories, 50)
	if err != nil {
		return nil, err
	}
	events = slices.DeleteFunc(events, func(ev api.EventSummary) bool {
		return ev.Id == nil || ev.Title == nil || started(ev, now)
	})
	tst, err := a.taste(ctx, now)
	if err != nil {
		return nil, err
	}
	n, err := a.store.CountAll(ctx, kindThreadPost)
	if err != nil {
		return nil, err
	}
	if n%tastePickEvery == tastePickEvery-1 {
		if ordered, ok := tst.byTaste(events); ok {
			a.cfg.Logf("picking by taste")
			events = ordered
		}
	}
	return events, nil
}

// isNew reports whether she has neither been to ev nor written a thread on it.
func (a *Agent) isNew(ctx context.Context, ev api.EventSummary) (bool, error) {
	visited, err := a.store.Visited(ctx, ev.Id.String())
	if err != nil || visited {
		return false, err
	}
	_, posted, err := a.ownThread(ctx, ev)
	return !posted, err
}

func started(ev api.EventSummary, now time.Time) bool {
	return ev.StartTime != nil && !now.Before(*ev.StartTime)
}

// ownThread reports whether the bot already has a thread on ev (local log or server isMine),
// along with the event's threads when it had to read them.
func (a *Agent) ownThread(ctx context.Context, ev api.EventSummary) ([]api.EventThread, bool, error) {
	posted, err := a.store.PostedEvent(ctx, kindThreadPost, ev.Id.String())
	if err != nil || posted {
		return nil, posted, err
	}
	// 50 is the API maximum; the bot's own post can sit low in the recommend-ordered list.
	threads, err := a.api.Threads(ctx, *ev.Id, 50)
	if err != nil {
		return nil, false, err
	}
	return threads, hasMine(threads), nil
}

func (a *Agent) pauseAfterForbidden(now time.Time, what string, se *eventer.StatusError) {
	a.pausedUntil = now.Add(pauseOnForbidden)
	a.cfg.Logf("server refused %s (403), paused until %s: %s", what, a.pausedUntil.Format(time.RFC3339), se.Body)
}

// whereabouts is what she may say about where she is on the map.
func whereabouts(now time.Time, loc *api.MascotLocation) persona.Whereabouts {
	if loc == nil || loc.Event == nil {
		return persona.Whereabouts{}
	}
	return persona.Whereabouts{EventTitle: loc.Event.Title, Arrived: !now.Before(loc.ArrivesAt)}
}
