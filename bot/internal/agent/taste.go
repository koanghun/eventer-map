package agent

import (
	"cmp"
	"context"
	"math"
	"slices"
	"time"

	"eventer-map-bot/internal/api"
	"eventer-map-bot/internal/persona"
	"eventer-map-bot/internal/store"
)

// Taste: what イベマちゃん likes grows from how people reacted to her posts, and fades so it can change.
// Code scores artists and categories; the LLM only mentions the top ones.
const (
	tasteWindow        = 180 * 24 * time.Hour // posts older than this no longer shape her taste
	tasteHalfLife      = 30 * 24 * time.Hour  // a reaction counts half after this long
	tasteRecommendCap  = 10                   // per post, so a few accounts cannot steer her taste
	tasteReplierCap    = 5                    // distinct repliers per post
	tasteReplierWeight = 2                    // a user who talks to her counts more than a recommend
	tasteMinScore      = 2.0                  // weaker scores are noise, not taste
	tastePickEvery     = 3                    // every third post picks by taste; the rest by attendance
	tasteInPrompt      = 3                    // top artists named in the post prompt
)

// taste is the decayed reaction score per top artist and per event category.
type taste struct {
	artists    map[string]float64
	categories map[string]float64
}

func newTaste(posts []store.Post, now time.Time) taste {
	t := taste{artists: map[string]float64{}, categories: map[string]float64{}}
	for _, p := range posts {
		w := 0.0
		if p.Recommends != nil {
			w += float64(min(*p.Recommends, tasteRecommendCap))
		}
		if p.Repliers != nil {
			w += float64(tasteReplierWeight * min(*p.Repliers, tasteReplierCap))
		}
		if w == 0 {
			continue
		}
		w *= math.Pow(0.5, float64(now.Sub(p.At))/float64(tasteHalfLife))
		if p.Artist != "" {
			t.artists[p.Artist] += w
		}
		if p.Category != "" {
			t.categories[p.Category] += w
		}
	}
	return t
}

func (a *Agent) taste(ctx context.Context, now time.Time) (taste, error) {
	posts, err := a.store.PostsBetween(ctx, kindThreadPost, now.Add(-tasteWindow), now.Add(time.Second))
	if err != nil {
		return taste{}, err
	}
	return newTaste(posts, now), nil
}

// score is how much the bot likes an event; only scores of at least tasteMinScore count.
func (t taste) score(ev api.EventSummary) float64 {
	s := 0.0
	if v := t.artists[deref(ev.TopArtistName)]; v >= tasteMinScore {
		s += v
	}
	if ev.Category != nil {
		if v := t.categories[string(*ev.Category)]; v >= tasteMinScore {
			s += v
		}
	}
	return s
}

func top(m map[string]float64, n int) []string {
	var keys []string
	for k, v := range m {
		if v >= tasteMinScore {
			keys = append(keys, k)
		}
	}
	slices.SortFunc(keys, func(x, y string) int { return cmp.Or(cmp.Compare(m[y], m[x]), cmp.Compare(x, y)) })
	return keys[:min(n, len(keys))]
}

func (t taste) persona() persona.Taste {
	return persona.Taste{Artists: top(t.artists, tasteInPrompt), Categories: top(t.categories, 1)}
}

// byTaste returns events ordered by taste score, ties kept in attendance order; ok is false
// when no event scores, so the caller keeps the attendance order.
func (t taste) byTaste(events []api.EventSummary) (ordered []api.EventSummary, ok bool) {
	ordered = slices.Clone(events)
	slices.SortStableFunc(ordered, func(x, y api.EventSummary) int { return cmp.Compare(t.score(y), t.score(x)) })
	return ordered, len(ordered) > 0 && t.score(ordered[0]) > 0
}

// countRepliers counts the distinct people (not the bot, not other bots) who replied to a thread.
func countRepliers(replies []api.EventThreadReply) int {
	seen := map[string]bool{}
	for _, r := range replies {
		if r.IsMine || r.Author == nil || r.Author.IsBot {
			continue
		}
		seen[r.Author.Id.String()] = true
	}
	return len(seen)
}
