// Package sharepreview serves crawler-facing HTML with per-event Open Graph / X Card meta tags
// for shared links (`/e/{eventId}`), then redirects browsers to the SPA event deep link.
package sharepreview

import (
	"context"
	"database/sql"
	"errors"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"

	"eventer-map-backend/internal/service"
)

const (
	siteName         = "Eventer Map"
	maxSharedArtists = 3
	// unsetTimeSentinelSecond marks a time the author left blank (see handler.isUnsetEventTime).
	unsetTimeSentinelSecond = 59
)

var eventLocation = time.FixedZone("UTC+9", 9*60*60)

type EventLoader interface {
	GetEventDetail(ctx context.Context, id uuid.UUID) (*service.EventDetail, error)
}

type pageData struct {
	Title       string
	Description string
	ImageURL    string
	CardType    string
	RedirectURL string
}

var pageTemplate = template.Must(template.New("share").Parse(`<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8">
<title>{{.Title}}</title>
<meta name="description" content="{{.Description}}">
<meta property="og:type" content="website">
<meta property="og:site_name" content="` + siteName + `">
<meta property="og:title" content="{{.Title}}">
<meta property="og:description" content="{{.Description}}">
{{- if .ImageURL}}
<meta property="og:image" content="{{.ImageURL}}">
<meta name="twitter:image" content="{{.ImageURL}}">
{{- end}}
<meta name="twitter:card" content="{{.CardType}}">
<meta name="twitter:title" content="{{.Title}}">
<meta name="twitter:description" content="{{.Description}}">
<meta http-equiv="refresh" content="0; url={{.RedirectURL}}">
</head>
<body>
<p><a href="{{.RedirectURL}}">{{.Title}}</a></p>
</body>
</html>
`))

// Register mounts GET /e/{eventId} on mux.
func Register(mux *http.ServeMux, loader EventLoader) {
	mux.HandleFunc("GET /e/{eventId}", func(w http.ResponseWriter, r *http.Request) {
		serve(w, r, loader)
	})
}

func serve(w http.ResponseWriter, r *http.Request, loader EventLoader) {
	eventID, err := uuid.Parse(r.PathValue("eventId"))
	if err != nil {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}

	detail, err := loader.GetEventDetail(r.Context(), eventID)
	if err != nil {
		if !errors.Is(err, service.ErrNotFound) {
			log.Printf("sharepreview: failed to load event %s: %v", eventID, err)
			// Transient failure: still send people to the event; don't let CloudFront cache this.
			w.Header().Set("Cache-Control", "no-store")
			http.Redirect(w, r, deepLink(eventID, ""), http.StatusFound)
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=300")
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}

	data := buildPageData(detail)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	if err := pageTemplate.Execute(w, data); err != nil {
		log.Printf("sharepreview: failed to render event %s: %v", eventID, err)
	}
}

func buildPageData(detail *service.EventDetail) pageData {
	ev := detail.Event
	date := eventDate(ev.StartTime, ev.OpeningTime, ev.EndTime)

	var descParts []string
	if ev.EventType == service.EventTypePeriod && date != "" {
		descParts = append(descParts, date+" ~ "+ev.EndTime.In(eventLocation).Format("2006-01-02"))
	} else if dateTime := formatDateTime(ev.StartTime, date); dateTime != "" {
		descParts = append(descParts, dateTime)
	}
	if detail.Venue != nil && detail.Venue.OfficialName != "" {
		descParts = append(descParts, detail.Venue.OfficialName)
	}

	var artistNames []string
	imageURL := ""
	for _, a := range detail.Artists {
		if a.OfficialName != "" {
			artistNames = append(artistNames, a.OfficialName)
		}
		if imageURL == "" && a.ProfileImageUrl.Valid {
			imageURL = absoluteImageURL(a.ProfileImageUrl.String)
		}
	}
	if len(artistNames) > 0 {
		shown := artistNames[:min(len(artistNames), maxSharedArtists)]
		artists := strings.Join(shown, ", ")
		if len(artistNames) > maxSharedArtists {
			artists += " …"
		}
		descParts = append(descParts, artists)
	}

	title := siteName
	if ev.Title != "" {
		title = ev.Title + " | " + siteName
	}

	return pageData{
		Title:       title,
		Description: strings.Join(descParts, " · "),
		ImageURL:    imageURL,
		// Artist profile images are square: the small "summary" card avoids awkward large-image crops.
		CardType:    "summary",
		RedirectURL: deepLink(ev.ID, date),
	}
}

// deepLink mirrors frontend buildEventShareUrl's query (`eventId`, `start`, `end`).
func deepLink(eventID uuid.UUID, date string) string {
	q := url.Values{}
	q.Set("eventId", eventID.String())
	if date != "" {
		q.Set("start", date)
		q.Set("end", date)
	}
	return "/?" + q.Encode()
}

func eventDate(start time.Time, opening sql.NullTime, end time.Time) string {
	switch {
	case !start.IsZero():
		return start.In(eventLocation).Format("2006-01-02")
	case opening.Valid && !opening.Time.IsZero():
		return opening.Time.In(eventLocation).Format("2006-01-02")
	case !end.IsZero():
		return end.In(eventLocation).Format("2006-01-02")
	}
	return ""
}

func formatDateTime(start time.Time, date string) string {
	if date == "" {
		return ""
	}
	if start.IsZero() || start.Second() == unsetTimeSentinelSecond {
		return date
	}
	return date + " " + start.In(eventLocation).Format("15:04")
}

// absoluteImageURL returns an absolute http(s) URL, or "". Same-origin paths
// (/artists/profiles/...) resolve against S3_PUBLIC_BASE_URL, the site CloudFront serves them from.
func absoluteImageURL(raw string) string {
	if strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//") && !strings.HasPrefix(raw, `/\`) {
		base := strings.TrimRight(strings.TrimSpace(os.Getenv("S3_PUBLIC_BASE_URL")), "/")
		if base == "" {
			return ""
		}
		raw = base + raw
	}
	if !isHTTPURL(raw) {
		return ""
	}
	return raw
}

func isHTTPURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != ""
}
