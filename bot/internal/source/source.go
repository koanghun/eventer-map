// Package source reads the operator-approved pages the bot may take event facts from.
package source

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"golang.org/x/net/html"

	"eventer-map-bot/internal/api"
)

// Source is one page listed by the operator, e.g. an official schedule page.
type Source struct {
	URL      string `json:"url"`
	Category string `json:"category,omitempty"` // LIVE (default), FESTIVAL, ...
	Venue    string `json:"venue,omitempty"`    // fixed venue for a venue's own schedule page
}

// Load reads a JSON array of sources. Only absolute http(s) URLs are accepted.
func Load(path string) ([]Source, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var out []Source
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	for i, s := range out {
		u, err := url.Parse(s.URL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return nil, fmt.Errorf("%s: source %d: not an http(s) URL: %q", path, i, s.URL)
		}
		if out[i].Category == "" {
			out[i].Category = string(api.LIVE)
		}
		if !api.EventCategory(out[i].Category).Valid() {
			return nil, fmt.Errorf("%s: source %d: unknown category %q", path, i, out[i].Category)
		}
	}
	return out, nil
}

const (
	userAgent = "EventerMapBot/0.1 (+https://eventermap.com)"
	maxBytes  = 3 << 20
)

// ErrDisallowed means robots.txt forbids fetching the page.
var ErrDisallowed = errors.New("disallowed by robots.txt")

type Fetcher struct {
	HTTP *http.Client
}

func NewFetcher() *Fetcher {
	return &Fetcher{HTTP: &http.Client{Timeout: 30 * time.Second, CheckRedirect: sameOrigin}}
}

// sameOrigin follows redirects only within the original scheme and host, so a redirect cannot
// lead the bot to another site or into the local network.
func sameOrigin(req *http.Request, via []*http.Request) error {
	if len(via) >= 5 {
		return errors.New("too many redirects")
	}
	first := via[0].URL
	if req.URL.Scheme != first.Scheme || req.URL.Host != first.Host {
		return fmt.Errorf("redirect to another origin (%s://%s) refused (list the final URL in sources)", req.URL.Scheme, req.URL.Host)
	}
	return nil
}

// Text fetches an HTML page, honouring robots.txt for the page and every redirect target,
// and returns its visible text.
func (f *Fetcher) Text(ctx context.Context, rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}
	allow, err := f.robots(ctx, u)
	if err != nil {
		return "", err
	}
	if !allow(u) {
		return "", ErrDisallowed
	}
	client := *f.HTTP
	check := client.CheckRedirect
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if check != nil {
			if err := check(req, via); err != nil {
				return err
			}
		}
		if req.URL.Host != u.Host || !allow(req.URL) {
			return fmt.Errorf("redirect to %s: %w", req.URL.Path, ErrDisallowed)
		}
		return nil
	}
	res, err := f.get(ctx, &client, rawURL)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("fetch %s: status %d", rawURL, res.StatusCode)
	}
	if ct := res.Header.Get("Content-Type"); ct != "" && !strings.Contains(ct, "html") {
		return "", fmt.Errorf("fetch %s: not HTML (%s)", rawURL, ct)
	}
	return VisibleText(io.LimitReader(res.Body, maxBytes))
}

func (f *Fetcher) get(ctx context.Context, client *http.Client, rawURL string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	return client.Do(req)
}

// robots reads the host's robots.txt once and returns a check for URLs on that host, applying
// the "*" and EventerMapBot groups. A missing robots.txt allows all; an unreachable one
// (5xx, network) is an error, so the bot never crawls when it cannot check.
func (f *Fetcher) robots(ctx context.Context, u *url.URL) (func(*url.URL) bool, error) {
	res, err := f.get(ctx, f.HTTP, u.Scheme+"://"+u.Host+"/robots.txt")
	if err != nil {
		return nil, fmt.Errorf("robots.txt: %w", err)
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode >= 500:
		return nil, fmt.Errorf("robots.txt: status %d", res.StatusCode)
	case res.StatusCode != http.StatusOK:
		return func(*url.URL) bool { return true }, nil
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 512<<10))
	if err != nil {
		return nil, fmt.Errorf("robots.txt: %w", err)
	}
	return func(t *url.URL) bool {
		path := t.EscapedPath()
		if path == "" {
			path = "/"
		}
		if t.RawQuery != "" {
			path += "?" + t.RawQuery
		}
		return RobotsAllow(bytes.NewReader(body), "EventerMapBot", path)
	}, nil
}

// RobotsAllow reports whether path may be fetched: the longest matching Allow/Disallow rule wins,
// from the group naming agent if there is one, else the "*" group. Wildcards are not supported,
// so a Disallow containing '*' or '$' disallows everything and such an Allow is ignored (the safe side).
func RobotsAllow(r io.Reader, agent, path string) bool {
	type rule struct {
		allow  bool
		prefix string
	}
	var (
		groups     = map[string][]rule{}
		current    []string
		lastWasUA  bool
		agentLower = strings.ToLower(agent)
	)
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := sc.Text()
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key, val = strings.ToLower(strings.TrimSpace(key)), strings.TrimSpace(val)
		switch key {
		case "user-agent":
			if !lastWasUA {
				current = nil
			}
			current = append(current, strings.ToLower(val))
			lastWasUA = true
		case "allow", "disallow":
			lastWasUA = false
			if key == "disallow" && val == "" {
				continue
			}
			if strings.ContainsAny(val, "*$") {
				if key == "allow" {
					continue // cannot evaluate it, so it must not open anything up
				}
				val = "/"
			}
			for _, ua := range current {
				groups[ua] = append(groups[ua], rule{allow: key == "allow", prefix: val})
			}
		default:
			lastWasUA = false
		}
	}
	rules, ok := groups[agentLower]
	if !ok {
		rules = groups["*"]
	}
	best, allowed := -1, true
	for _, rl := range rules {
		if strings.HasPrefix(path, rl.prefix) && len(rl.prefix) > best {
			best, allowed = len(rl.prefix), rl.allow
		}
	}
	return allowed
}

var skipped = map[string]bool{"script": true, "style": true, "noscript": true, "template": true, "svg": true, "head": true}

var blocks = map[string]bool{
	"p": true, "div": true, "br": true, "li": true, "tr": true, "td": true, "th": true, "dt": true, "dd": true,
	"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true, "section": true, "article": true,
	"header": true, "footer": true, "table": true, "ul": true, "ol": true, "dl": true, "time": true,
}

// VisibleText returns the page's human-visible text, one block per line.
func VisibleText(r io.Reader) (string, error) {
	z := html.NewTokenizer(r)
	var b strings.Builder
	skip := 0
	for {
		switch z.Next() {
		case html.ErrorToken:
			if errors.Is(z.Err(), io.EOF) {
				return tidy(b.String()), nil
			}
			return "", z.Err()
		case html.StartTagToken, html.SelfClosingTagToken:
			name, _ := z.TagName()
			tag := string(name)
			if skipped[tag] && z.Token().Type == html.StartTagToken {
				skip++
			}
			if blocks[tag] {
				b.WriteByte('\n')
			}
		case html.EndTagToken:
			name, _ := z.TagName()
			tag := string(name)
			if skipped[tag] && skip > 0 {
				skip--
			}
			if blocks[tag] {
				b.WriteByte('\n')
			}
		case html.TextToken:
			if skip == 0 {
				b.Write(z.Text())
				b.WriteByte(' ')
			}
		}
	}
}

func tidy(s string) string {
	var lines []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.Join(strings.Fields(l), " "); l != "" {
			lines = append(lines, l)
		}
	}
	return strings.Join(lines, "\n")
}
