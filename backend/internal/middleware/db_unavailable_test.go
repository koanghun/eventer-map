package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

type fakePinger struct {
	err   error
	calls int
}

func (f *fakePinger) PingContext(context.Context) error {
	f.calls++
	return f.err
}

func serve(t *testing.T, db *fakePinger, status int) *httptest.ResponseRecorder {
	t.Helper()
	h := DBUnavailable(db)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"error":"original"}`))
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/events", nil))
	return rec
}

func TestDBUnavailable_RewritesServerErrorWhenDBDown(t *testing.T) {
	db := &fakePinger{err: errors.New("connection refused")}
	rec := serve(t, db, http.StatusInternalServerError)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not valid JSON: %q", rec.Body.String())
	}
	if body["code"] != "DB_UNAVAILABLE" {
		t.Fatalf("code = %q, want DB_UNAVAILABLE", body["code"])
	}
}

func TestDBUnavailable_KeepsServerErrorWhenDBUp(t *testing.T) {
	db := &fakePinger{}
	rec := serve(t, db, http.StatusInternalServerError)

	if rec.Code != http.StatusInternalServerError || rec.Body.String() != `{"error":"original"}` {
		t.Fatalf("got %d %q, want original 500 response", rec.Code, rec.Body.String())
	}
	if db.calls != 1 {
		t.Fatalf("ping calls = %d, want 1", db.calls)
	}
}

func TestDBUnavailable_ImplicitOKOnWriteSkipsPing(t *testing.T) {
	db := &fakePinger{err: errors.New("down")}
	h := DBUnavailable(db)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`ok`))
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ping", nil))

	if rec.Code != http.StatusOK || rec.Body.String() != "ok" {
		t.Fatalf("got %d %q, want 200 \"ok\"", rec.Code, rec.Body.String())
	}
	if db.calls != 0 {
		t.Fatalf("ping calls = %d, want 0", db.calls)
	}
}

func TestDBUnavailable_SkipsPingForNonServerErrors(t *testing.T) {
	db := &fakePinger{err: errors.New("down")}
	for _, status := range []int{http.StatusOK, http.StatusBadRequest, http.StatusNotFound} {
		rec := serve(t, db, status)
		if rec.Code != status {
			t.Fatalf("status = %d, want %d", rec.Code, status)
		}
	}
	if db.calls != 0 {
		t.Fatalf("ping calls = %d, want 0", db.calls)
	}
}
