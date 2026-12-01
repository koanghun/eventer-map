package middleware

import (
	"context"
	"log"
	"net/http"
	"time"
)

// DBPinger is satisfied by *sql.DB.
type DBPinger interface {
	PingContext(ctx context.Context) error
}

const dbPingTimeout = 2 * time.Second

// DBUnavailable rewrites 5xx responses to 503 DB_UNAVAILABLE when the database is unreachable,
// so clients can tell a DB outage apart from other server errors.
func DBUnavailable(db DBPinger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(&dbAwareWriter{ResponseWriter: w, db: db, ctx: r.Context()}, r)
		})
	}
}

type dbAwareWriter struct {
	http.ResponseWriter
	db          DBPinger
	ctx         context.Context
	wroteHeader bool
	replaced    bool
}

func (w *dbAwareWriter) WriteHeader(status int) {
	if w.wroteHeader {
		return
	}
	w.wroteHeader = true
	if status >= http.StatusInternalServerError && w.dbDown() {
		w.replaced = true
		h := w.ResponseWriter.Header()
		h.Del("Content-Length")
		h.Set("Content-Type", "application/json")
		w.ResponseWriter.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.ResponseWriter.Write([]byte(`{"error":"Database is unavailable","code":"DB_UNAVAILABLE"}`))
		return
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *dbAwareWriter) Write(b []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	if w.replaced {
		return len(b), nil
	}
	return w.ResponseWriter.Write(b)
}

func (w *dbAwareWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *dbAwareWriter) dbDown() bool {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(w.ctx), dbPingTimeout)
	defer cancel()
	if err := w.db.PingContext(ctx); err != nil {
		log.Printf("[DB_UNAVAILABLE] ping failed after 5xx response: %v", err)
		return true
	}
	return false
}
