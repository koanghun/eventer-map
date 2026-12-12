package agent

import (
	"context"
	"time"
)

// heartbeatEvery leaves room for two lost heartbeats before the server's 15-minute cutoff.
const heartbeatEvery = 5 * time.Minute

// KeepAlive tells the server she is awake until ctx is done. It runs beside Tick, because one cycle
// can take longer than the server's cutoff while the LLM is writing.
func (a *Agent) KeepAlive(ctx context.Context) {
	failing := false
	for {
		if err := a.api.Heartbeat(ctx); err != nil && ctx.Err() == nil {
			if !failing {
				a.cfg.Logf("heartbeat failed, the site may show her as away: %v", err)
			}
			failing = true
		} else {
			failing = false
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(a.heartbeatEvery):
		}
	}
}
