package sharepreview

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"eventer-map-backend/internal/repository"
	"eventer-map-backend/internal/service"
)

type fakeLoader struct {
	detail *service.EventDetail
	err    error
}

func (f fakeLoader) GetEventDetail(_ context.Context, _ uuid.UUID) (*service.EventDetail, error) {
	return f.detail, f.err
}

func doRequest(t *testing.T, loader EventLoader, path string) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	Register(mux, loader)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestServeRendersEventMetaAndRedirect(t *testing.T) {
	id := uuid.MustParse("11111111-2222-3333-4444-555555555555")
	start := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC) // 18:00 UTC+9
	loader := fakeLoader{detail: &service.EventDetail{
		Event: repository.Event{ID: id, Title: `Live <"Night">`, StartTime: start, EndTime: start.Add(2 * time.Hour)},
		Venue: &repository.Venue{OfficialName: "Zepp"},
		Artists: []repository.Artist{
			{OfficialName: "A"},
			{OfficialName: "B", ProfileImageUrl: sql.NullString{String: "https://cdn.example.com/b.jpg", Valid: true}},
			{OfficialName: "C"},
			{OfficialName: "D"},
		},
	}}

	rec := doRequest(t, loader, "/e/"+id.String())
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
		t.Fatalf("Content-Type = %q", got)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`<meta property="og:title" content="Live &lt;&#34;Night&#34;&gt; | Eventer Map">`,
		`<meta property="og:description" content="2026-12-24 18:00 · Zepp · A, B, C …">`,
		`<meta property="og:image" content="https://cdn.example.com/b.jpg">`,
		`<meta name="twitter:card" content="summary">`,
		`url=/?end=2026-12-24&amp;eventId=11111111-2222-3333-4444-555555555555&amp;start=2026-12-24`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q\n%s", want, body)
		}
	}
}

func TestServeOmitsUnsetTimeAndImage(t *testing.T) {
	id := uuid.New()
	start := time.Date(2026, 12, 24, 14, 59, 59, 0, time.UTC) // sentinel second → time unset
	rec := doRequest(t, fakeLoader{detail: &service.EventDetail{
		Event: repository.Event{ID: id, Title: "T", StartTime: start},
	}}, "/e/"+id.String())

	body := rec.Body.String()
	if !strings.Contains(body, `<meta property="og:description" content="2026-12-24">`) {
		t.Errorf("expected date-only description\n%s", body)
	}
	if strings.Contains(body, "og:image") {
		t.Errorf("expected no og:image\n%s", body)
	}
}

func TestServeRedirects(t *testing.T) {
	id := uuid.New()
	cases := []struct {
		name         string
		path         string
		loader       fakeLoader
		wantLocation string
		wantCache    string
	}{
		{"invalid id", "/e/not-a-uuid", fakeLoader{}, "/", ""},
		{"not found", "/e/" + id.String(), fakeLoader{err: service.ErrNotFound}, "/", "public, max-age=300"},
		{"db error", "/e/" + id.String(), fakeLoader{err: errors.New("boom")}, "/?eventId=" + id.String(), "no-store"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := doRequest(t, tc.loader, tc.path)
			if rec.Code != http.StatusFound {
				t.Fatalf("status = %d, want 302", rec.Code)
			}
			if got := rec.Header().Get("Location"); got != tc.wantLocation {
				t.Errorf("Location = %q, want %q", got, tc.wantLocation)
			}
			if got := rec.Header().Get("Cache-Control"); got != tc.wantCache {
				t.Errorf("Cache-Control = %q, want %q", got, tc.wantCache)
			}
		})
	}
}

func TestAbsoluteImageURL(t *testing.T) {
	t.Setenv("S3_PUBLIC_BASE_URL", "https://eventermap.com/")
	cases := map[string]string{
		"/artists/profiles/a.jpg":         "https://eventermap.com/artists/profiles/a.jpg",
		"https://cdn.example.com/b.jpg":   "https://cdn.example.com/b.jpg",
		"//evil.example/a.jpg":            "",
		`/\evil.example/a.jpg`:            "",
		"javascript:alert(1)":             "",
		"artists/profiles/no-leading.jpg": "",
	}
	for raw, want := range cases {
		if got := absoluteImageURL(raw); got != want {
			t.Errorf("absoluteImageURL(%q) = %q, want %q", raw, got, want)
		}
	}

	t.Setenv("S3_PUBLIC_BASE_URL", "")
	if got := absoluteImageURL("/artists/profiles/a.jpg"); got != "" {
		t.Errorf("without a base URL, a path must not become og:image, got %q", got)
	}
}
