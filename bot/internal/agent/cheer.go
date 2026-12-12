package agent

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"eventer-map-bot/internal/api"
	"eventer-map-bot/internal/eventer"
)

// cheerMax mirrors the backend's MaxBotUltraOrangePerUse: a larger amount is refused with 400.
const cheerMax = 5

// cheerAmount is how many ultra oranges ev is worth to her: one per point of taste for its top artist.
// The category does not count, as she only visits lives and festivals and would come to cheer for all of them.
func (t taste) cheerAmount(ev api.EventSummary) int {
	v := t.artists[deref(ev.TopArtistName)]
	if v < tasteMinScore {
		return 0
	}
	return min(int(v), cheerMax)
}

// cheer spends ultra oranges on the event she is staying at if she likes it, and reports whether she has
// cheered for it in this stay. A failure is only logged: her thread does not depend on it.
func (a *Agent) cheer(ctx context.Context, ev api.EventSummary, tst taste) bool {
	n := tst.cheerAmount(ev)
	if n == 0 {
		return false
	}
	if !a.cfg.Post {
		a.cfg.Logf("[dry-run] would use %d ultra orange(s) on %q", n, deref(ev.Title))
		return true
	}
	res, err := a.api.UseUltraOrange(ctx, *ev.Id, n)
	if outcomeUnknown(err) {
		// The server may have spent them before the answer was lost. Asking again is safe, as it
		// allows one use per stay, and tells which it was.
		res, err = a.api.UseUltraOrange(ctx, *ev.Id, n)
	}
	if usedInThisStay(err) {
		return true
	}
	if err != nil {
		a.cfg.Logf("no ultra orange on %q: %v", deref(ev.Title), err)
		return false
	}
	a.cfg.Logf("used %d ultra orange(s) on %q, %d left", n, deref(ev.Title), res.RemainingUltraOranges)
	return true
}

// outcomeUnknown reports whether err leaves open what the server did: no answer, or a server error.
func outcomeUnknown(err error) bool {
	var se *eventer.StatusError
	if errors.As(err, &se) {
		return se.Status >= http.StatusInternalServerError
	}
	return err != nil
}

// usedInThisStay reports the server's own refusal of a second use. The API gateway also answers 429 under
// load, without the code, and then nothing was spent.
func usedInThisStay(err error) bool {
	var se *eventer.StatusError
	return errors.As(err, &se) && se.Status == http.StatusTooManyRequests && strings.Contains(se.Body, "BOT_RATE_LIMITED")
}
