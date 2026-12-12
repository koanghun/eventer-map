package agent

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"eventer-map-bot/internal/api"
)

const cheeredPrompt = "UOを折って応援した"

func TestCheerAmountFollowsTheTopArtistOnly(t *testing.T) {
	live := api.LIVE
	tst := taste{
		artists:    map[string]float64{"weak": 1.9, "liked": 2.9, "loved": 40},
		categories: map[string]float64{"LIVE": 100},
	}
	for artist, want := range map[string]int{"weak": 0, "liked": 2, "loved": cheerMax, "unknown": 0, "": 0} {
		if got := tst.cheerAmount(api.EventSummary{TopArtistName: &artist, Category: &live}); got != want {
			t.Errorf("%q: %d, want %d", artist, got, want)
		}
	}
}

func TestCheersForALikedEventAndSaysSo(t *testing.T) {
	const liked, other = "夜明けのシグナル", "ミルキーステップ" // the seeded taste is for the first
	ok := cheerAnswer{http.StatusOK, ""}
	used := cheerAnswer{http.StatusTooManyRequests, `{"code":"BOT_RATE_LIMITED"}`}
	gateway := cheerAnswer{http.StatusTooManyRequests, `{"message":"Too Many Requests"}`}
	poor := cheerAnswer{http.StatusConflict, `{"code":"INSUFFICIENT_ULTRA_ORANGE"}`}
	refused := cheerAnswer{http.StatusForbidden, `{"code":"BOT_NOT_ALLOWED"}`}
	broken := cheerAnswer{http.StatusBadGateway, ""}
	for name, tc := range map[string]struct {
		artist  string
		post    bool
		answers []cheerAnswer
		sent    []int
		mention bool
	}{
		"liked":                        {liked, true, []cheerAnswer{ok}, []int{5}, true},
		"not liked":                    {other, true, []cheerAnswer{ok}, nil, false},
		"dry run":                      {liked, false, []cheerAnswer{ok}, nil, true},
		"balance too low":              {liked, true, []cheerAnswer{poor}, []int{5}, false},
		"already used in this stay":    {liked, true, []cheerAnswer{used}, []int{5}, true},
		"throttled by the gateway":     {liked, true, []cheerAnswer{gateway}, []int{5}, false},
		"backend refuses bots":         {liked, true, []cheerAnswer{refused}, []int{5}, false},
		"answer lost after spending":   {liked, true, []cheerAnswer{broken, used}, []int{5, 5}, true},
		"failed once, then spent":      {liked, true, []cheerAnswer{broken, ok}, []int{5, 5}, true},
		"still failing: claim nothing": {liked, true, []cheerAnswer{broken}, []int{5, 5}, false},
	} {
		t.Run(name, func(t *testing.T) {
			now := time.Now()
			f := &fakeWorld{cheerAnswers: tc.answers, events: []map[string]any{
				{"id": eventID, "title": "冬の定期公演", "date": "2026-12-20", "topArtistName": tc.artist, "category": "LIVE"},
			}}
			a, st := newAgent(t, f, tc.post, &now)
			seedPosts(t, st, now, 2)
			if err := a.Tick(context.Background()); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(f.cheers, tc.sent) {
				t.Errorf("ultra oranges sent = %v, want %v", f.cheers, tc.sent)
			}
			prompts := f.promptsWith("行きたい気持ちを伝える投稿")
			if len(prompts) != 1 || strings.Contains(prompts[0], cheeredPrompt) != tc.mention {
				t.Errorf("prompts = %q, want one with mention = %v", prompts, tc.mention)
			}
			if wrote := len(f.posts) == 1; wrote != tc.post {
				t.Errorf("threads = %d; cheering must not decide whether she posts", len(f.posts))
			}
		})
	}
}
