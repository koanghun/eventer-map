package source

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRobotsAllow(t *testing.T) {
	const robots = `
User-agent: *
Disallow: /private/
Allow: /private/schedule

User-agent: BadBot
Disallow: /

User-agent: EventerMapBot
User-agent: OtherBot
Disallow: /members
`
	cases := []struct {
		agent, path string
		want        bool
	}{
		{"SomeBot", "/schedule", true},
		{"SomeBot", "/private/x", false},
		{"SomeBot", "/private/schedule/2026", true}, // longer Allow wins
		{"EventerMapBot", "/private/x", true},       // own group replaces "*"
		{"EventerMapBot", "/members/list", false},
	}
	for _, c := range cases {
		if got := RobotsAllow(strings.NewReader(robots), c.agent, c.path); got != c.want {
			t.Errorf("%s %s = %v, want %v", c.agent, c.path, got, c.want)
		}
	}
	if RobotsAllow(strings.NewReader("User-agent: *\nDisallow: /*.php$"), "EventerMapBot", "/schedule") {
		t.Error("wildcard rules must be treated as disallowing everything")
	}
	if RobotsAllow(strings.NewReader("User-agent: *\nAllow: /$\nDisallow: /"), "EventerMapBot", "/schedule") {
		t.Error("an Allow with a wildcard must not open up a disallowed site")
	}
	if !RobotsAllow(strings.NewReader("User-agent: *\nDisallow:"), "EventerMapBot", "/x") {
		t.Error("empty Disallow allows all")
	}
}

func TestVisibleText(t *testing.T) {
	page := `<html><head><title>t</title><style>.a{}</style></head><body>
<script>var x = "ignored";</script>
<h1>SCHEDULE</h1><ul><li>2026.12.20 <b>夜明けの</b>シグナル</li><li>OPEN 18:00</li></ul></body></html>`
	got, err := VisibleText(strings.NewReader(page))
	if err != nil {
		t.Fatal(err)
	}
	want := "SCHEDULE\n2026.12.20 夜明けの シグナル\nOPEN 18:00"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestFetchHonoursRobots(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/robots.txt", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("User-agent: *\nDisallow: /secret\n"))
	})
	mux.HandleFunc("/schedule", func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.UserAgent(), "EventerMapBot/") {
			t.Errorf("user agent = %q", r.UserAgent())
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<p>ok</p>"))
	})
	mux.HandleFunc("/secret", func(http.ResponseWriter, *http.Request) { t.Error("fetched a disallowed page") })
	srv := httptest.NewServer(mux)
	defer srv.Close()

	f := NewFetcher()
	if got, err := f.Text(context.Background(), srv.URL+"/schedule"); err != nil || got != "ok" {
		t.Fatalf("Text = %q, %v", got, err)
	}
	if _, err := f.Text(context.Background(), srv.URL+"/secret"); !errors.Is(err, ErrDisallowed) {
		t.Fatalf("err = %v, want ErrDisallowed", err)
	}
}

func TestFetchStopsWhenRobotsIsUnreachable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		t.Error("fetched a page without checking robots.txt")
	}))
	defer srv.Close()
	if _, err := NewFetcher().Text(context.Background(), srv.URL+"/schedule"); err == nil {
		t.Fatal("want an error when robots.txt returns 5xx")
	}
}

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	ok := filepath.Join(dir, "ok.json")
	_ = os.WriteFile(ok, []byte(`[{"url":"https://example.com/schedule","venue":"渋谷WWW X"}]`), 0o600)
	got, err := Load(ok)
	if err != nil || len(got) != 1 || got[0].Category != "LIVE" || got[0].Venue != "渋谷WWW X" {
		t.Fatalf("Load = %+v, %v", got, err)
	}
	cat := filepath.Join(dir, "cat.json")
	_ = os.WriteFile(cat, []byte(`[{"url":"https://example.com/","category":"LIVES"}]`), 0o600)
	if _, err := Load(cat); err == nil {
		t.Fatal("unknown category accepted")
	}
	bad := filepath.Join(dir, "bad.json")
	_ = os.WriteFile(bad, []byte(`[{"url":"file:///etc/passwd"}]`), 0o600)
	if _, err := Load(bad); err == nil {
		t.Fatal("non-http URL accepted")
	}
}

func TestFetchRefusesCrossOriginRedirects(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/robots.txt" {
			t.Error("followed a redirect to another host")
		}
	}))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/robots.txt":
			w.WriteHeader(http.StatusNotFound)
		case "/moved":
			http.Redirect(w, r, "/schedule", http.StatusFound)
		case "/away":
			http.Redirect(w, r, other.URL+"/admin", http.StatusFound)
		case "/schedule":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<p>ok</p>"))
		}
	}))
	defer srv.Close()

	f := NewFetcher()
	if got, err := f.Text(context.Background(), srv.URL+"/moved"); err != nil || got != "ok" {
		t.Fatalf("same-origin redirect: %q, %v", got, err)
	}
	if _, err := f.Text(context.Background(), srv.URL+"/away"); err == nil {
		t.Fatal("cross-origin redirect followed")
	}
}

func TestFetchRechecksRobotsOnRedirect(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/robots.txt":
			_, _ = w.Write([]byte("User-agent: *\nDisallow: /secret\n"))
		case "/moved":
			http.Redirect(w, r, "/secret/schedule", http.StatusFound)
		case "/secret/schedule":
			t.Error("fetched a path robots.txt disallows")
		}
	}))
	defer srv.Close()

	_, err := NewFetcher().Text(context.Background(), srv.URL+"/moved")
	if !errors.Is(err, ErrDisallowed) {
		t.Fatalf("err = %v, want ErrDisallowed", err)
	}
}
