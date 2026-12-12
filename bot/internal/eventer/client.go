// Package eventer wraps the generated Eventer Map API client with bot-account login.
package eventer

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"eventer-map-bot/internal/api"

	openapi_types "github.com/oapi-codegen/runtime/types"
)

// StatusError is a non-success API response; callers branch on Status (e.g. 403, 429).
type StatusError struct {
	Op     string
	Status int
	Body   string
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("%s: status %d: %s", e.Op, e.Status, e.Body)
}

// Client logs in with email/password and re-logs in when the 15-minute access token expires.
// The refresh cookie is Secure-only in production, so re-login is simpler than refresh.
type Client struct {
	api      *api.ClientWithResponses
	email    string
	password string

	loginMu sync.Mutex // one login at a time
	mu      sync.Mutex // guards token
	token   string
}

func New(baseURL, email, password string) (*Client, error) {
	c := &Client{email: email, password: password}
	ac, err := api.NewClientWithResponses(baseURL,
		api.WithHTTPClient(&http.Client{Timeout: 30 * time.Second}),
		api.WithRequestEditorFn(c.authorize))
	if err != nil {
		return nil, err
	}
	c.api = ac
	return c, nil
}

// HasCredentials reports whether authenticated calls (posting, isMine) are possible.
func (c *Client) HasCredentials() bool { return c.email != "" && c.password != "" }

func (c *Client) authorize(_ context.Context, req *http.Request) error {
	if token := c.currentToken(); token != "" && !strings.HasSuffix(req.URL.Path, "/auth/login") {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return nil
}

func (c *Client) currentToken() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.token
}

// login replaces the stale token, unless another goroutine already has. The old token stays in place
// until then: sent without one, a request to a public endpoint would succeed as an anonymous reader.
func (c *Client) login(ctx context.Context, stale string) error {
	if !c.HasCredentials() {
		return errors.New("bot credentials are not set")
	}
	c.loginMu.Lock()
	defer c.loginMu.Unlock()
	if c.currentToken() != stale {
		return nil
	}
	res, err := c.api.PostAuthLoginWithResponse(ctx, api.LocalLoginRequest{
		Email:    openapi_types.Email(c.email),
		Password: c.password,
	})
	if err != nil {
		return fmt.Errorf("login: %w", err)
	}
	if res.JSON200 == nil {
		return fmt.Errorf("login: status %d", res.StatusCode())
	}
	c.mu.Lock()
	c.token = res.JSON200.AccessToken
	c.mu.Unlock()
	return nil
}

// withAuth runs call, logging in first if needed and once more on 401.
func (c *Client) withAuth(ctx context.Context, call func() (int, error)) error {
	token := c.currentToken()
	if token == "" {
		if err := c.login(ctx, ""); err != nil {
			return err
		}
		token = c.currentToken()
	}
	// A 401 comes back together with a non-nil error, so check the status first.
	status, err := call()
	if status != http.StatusUnauthorized {
		return err
	}
	if err := c.login(ctx, token); err != nil {
		return err
	}
	_, err = call()
	return err
}

// UpcomingEvents lists approved events between from and to, most-attended first.
func (c *Client) UpcomingEvents(ctx context.Context, from, to time.Time, categories []api.EventCategory, limit int) ([]api.EventSummary, error) {
	upcoming := api.Upcoming
	approved := api.GetEventsParamsStatus("APPROVED")
	params := &api.GetEventsParams{
		StartDate: &openapi_types.Date{Time: from},
		EndDate:   &openapi_types.Date{Time: to},
		TimeRange: &upcoming,
		Status:    &approved,
		Limit:     &limit,
	}
	if len(categories) > 0 {
		params.Category = &categories
	}
	res, err := c.api.GetEventsWithResponse(ctx, params)
	if err != nil {
		return nil, err
	}
	if res.JSON200 == nil || res.JSON200.Events == nil {
		return nil, fmt.Errorf("list events: status %d", res.StatusCode())
	}
	return *res.JSON200.Events, nil
}

// Event returns one event in the shape of the event list.
func (c *Client) Event(ctx context.Context, id openapi_types.UUID) (*api.EventSummary, error) {
	res, err := c.api.GetEventsEventIdWithResponse(ctx, id)
	if err != nil {
		return nil, err
	}
	if res.JSON200 == nil {
		return nil, &StatusError{Op: "get event", Status: res.StatusCode(), Body: string(res.Body)}
	}
	e := res.JSON200
	out := &api.EventSummary{Id: &id, Title: e.Title, Date: e.Date, StartTime: e.StartTime, Category: e.Category}
	if e.Venue != nil {
		out.VenueName = e.Venue.OfficialName
	}
	// Artists come highest-rated first, the same order that picks the list's top artist.
	if e.Artists != nil && len(*e.Artists) > 0 {
		out.TopArtistName = (*e.Artists)[0].OfficialName
	}
	return out, nil
}

// MascotLocation returns the mascot's latest trip, or nil if it has none to show.
func (c *Client) MascotLocation(ctx context.Context) (*api.MascotLocation, error) {
	res, err := c.api.GetMascotLocationWithResponse(ctx)
	if err != nil {
		return nil, err
	}
	if res.JSON200 == nil {
		return nil, &StatusError{Op: "get mascot location", Status: res.StatusCode(), Body: string(res.Body)}
	}
	return res.JSON200.Location, nil
}

// Heartbeat tells the server the bot is running, so that the site can show イベマちゃん as active.
func (c *Client) Heartbeat(ctx context.Context) error {
	return c.withAuth(ctx, func() (int, error) {
		res, err := c.api.SendMascotHeartbeatWithResponse(ctx)
		if err != nil {
			return 0, err
		}
		if res.StatusCode() != http.StatusNoContent {
			return res.StatusCode(), &StatusError{Op: "heartbeat", Status: res.StatusCode(), Body: string(res.Body)}
		}
		return res.StatusCode(), nil
	})
}

// Depart sends the mascot to the event; the server decides when it arrives.
func (c *Client) Depart(ctx context.Context, eventID openapi_types.UUID) (*api.MascotLocation, error) {
	var out *api.MascotLocation
	err := c.withAuth(ctx, func() (int, error) {
		res, err := c.api.DepartMascotWithResponse(ctx, api.MascotDestinationInput{EventId: eventID})
		if err != nil {
			return 0, err
		}
		if res.JSON200 == nil {
			return res.StatusCode(), &StatusError{Op: "depart", Status: res.StatusCode(), Body: string(res.Body)}
		}
		out = res.JSON200
		return res.StatusCode(), nil
	})
	return out, err
}

// Threads returns the top threads of an event. When logged in, IsMine marks the bot's own posts.
func (c *Client) Threads(ctx context.Context, eventID openapi_types.UUID, limit int) ([]api.EventThread, error) {
	var out []api.EventThread
	call := func() (int, error) {
		res, err := c.api.ListEventThreadsWithResponse(ctx, eventID, &api.ListEventThreadsParams{Limit: &limit})
		if err != nil {
			return 0, err
		}
		if res.JSON200 == nil {
			return res.StatusCode(), &StatusError{Op: "list threads", Status: res.StatusCode(), Body: string(res.Body)}
		}
		out = res.JSON200.Threads
		return res.StatusCode(), nil
	}
	if !c.HasCredentials() {
		_, err := call()
		return out, err
	}
	return out, c.withAuth(ctx, call)
}

// UseUltraOrange spends amount of the bot's ultra oranges on the event it is staying at.
func (c *Client) UseUltraOrange(ctx context.Context, eventID openapi_types.UUID, amount int) (*api.UltraOrangeResult, error) {
	var out *api.UltraOrangeResult
	err := c.withAuth(ctx, func() (int, error) {
		res, err := c.api.PostEventsEventIdUltraOrangeWithResponse(ctx, eventID, api.UltraOrangeInput{Amount: amount})
		if err != nil {
			return 0, err
		}
		if res.JSON200 == nil {
			return res.StatusCode(), &StatusError{Op: "use ultra orange", Status: res.StatusCode(), Body: string(res.Body)}
		}
		out = res.JSON200
		return res.StatusCode(), nil
	})
	return out, err
}

// PostThread creates a thread on the event as the bot account.
func (c *Client) PostThread(ctx context.Context, eventID openapi_types.UUID, content string) (*api.EventThread, error) {
	var out *api.EventThread
	err := c.withAuth(ctx, func() (int, error) {
		res, err := c.api.CreateEventThreadWithResponse(ctx, eventID, api.EventThreadInput{Content: content})
		if err != nil {
			return 0, err
		}
		if res.JSON201 == nil {
			return res.StatusCode(), &StatusError{Op: "create thread", Status: res.StatusCode(), Body: string(res.Body)}
		}
		out = res.JSON201
		return res.StatusCode(), nil
	})
	return out, err
}

// Venues searches venues by name (normalized partial match on the server).
func (c *Client) Venues(ctx context.Context, query string) ([]api.VenueSummary, error) {
	limit := 20
	res, err := c.api.GetVenuesSearchWithResponse(ctx, &api.GetVenuesSearchParams{Query: query, Limit: &limit})
	if err != nil {
		return nil, err
	}
	if res.JSON200 == nil {
		return nil, &StatusError{Op: "search venues", Status: res.StatusCode(), Body: string(res.Body)}
	}
	return *res.JSON200, nil
}

// ApprovedArtists searches approved artists by name.
func (c *Client) ApprovedArtists(ctx context.Context, query string) ([]api.ArtistSummary, error) {
	limit := 20
	approved := api.GetArtistsParamsStatusAPPROVED
	res, err := c.api.GetArtistsWithResponse(ctx, &api.GetArtistsParams{Query: &query, Status: &approved, Limit: &limit})
	if err != nil {
		return nil, err
	}
	if res.JSON200 == nil {
		return nil, &StatusError{Op: "search artists", Status: res.StatusCode(), Body: string(res.Body)}
	}
	return *res.JSON200, nil
}

// EventsAt lists approved and pending events at the venue on day, to avoid registering duplicates.
func (c *Client) EventsAt(ctx context.Context, venueID openapi_types.UUID, day time.Time) ([]api.EventSummary, error) {
	var out []api.EventSummary
	limit := 100
	for _, st := range []api.GetEventsParamsStatus{api.GetEventsParamsStatusAPPROVED, api.GetEventsParamsStatusPENDING} {
		status := st
		res, err := c.api.GetEventsWithResponse(ctx, &api.GetEventsParams{
			StartDate: &openapi_types.Date{Time: day},
			EndDate:   &openapi_types.Date{Time: day},
			VenueId:   &venueID,
			Status:    &status,
			Limit:     &limit,
		})
		if err != nil {
			return nil, err
		}
		if res.JSON200 == nil || res.JSON200.Events == nil {
			return nil, &StatusError{Op: "list events at venue", Status: res.StatusCode(), Body: string(res.Body)}
		}
		out = append(out, *res.JSON200.Events...)
	}
	return out, nil
}

// Me returns the bot account's display name, so it can tell when a reply is addressed to someone else.
func (c *Client) Me(ctx context.Context) (string, error) {
	var name string
	err := c.withAuth(ctx, func() (int, error) {
		res, err := c.api.GetUsersMeWithResponse(ctx)
		if err != nil {
			return 0, err
		}
		if res.JSON200 == nil || res.JSON200.DisplayName == nil {
			return res.StatusCode(), &StatusError{Op: "get me", Status: res.StatusCode(), Body: string(res.Body)}
		}
		name = *res.JSON200.DisplayName
		return res.StatusCode(), nil
	})
	return name, err
}

// Notifications returns the newest replies to the bot's threads and mentions of the bot.
func (c *Client) Notifications(ctx context.Context, limit int) ([]api.UserNotification, error) {
	var out []api.UserNotification
	err := c.withAuth(ctx, func() (int, error) {
		res, err := c.api.ListMyNotificationsWithResponse(ctx, &api.ListMyNotificationsParams{Limit: &limit})
		if err != nil {
			return 0, err
		}
		if res.JSON200 == nil {
			return res.StatusCode(), &StatusError{Op: "list notifications", Status: res.StatusCode(), Body: string(res.Body)}
		}
		out = res.JSON200.Notifications
		return res.StatusCode(), nil
	})
	return out, err
}

// Replies returns a thread's replies, oldest first.
func (c *Client) Replies(ctx context.Context, threadID openapi_types.UUID, limit int) ([]api.EventThreadReply, error) {
	var out []api.EventThreadReply
	err := c.withAuth(ctx, func() (int, error) {
		res, err := c.api.ListEventThreadRepliesWithResponse(ctx, threadID, &api.ListEventThreadRepliesParams{Limit: &limit})
		if err != nil {
			return 0, err
		}
		if res.JSON200 == nil {
			return res.StatusCode(), &StatusError{Op: "list replies", Status: res.StatusCode(), Body: string(res.Body)}
		}
		out = res.JSON200.Replies
		return res.StatusCode(), nil
	})
	return out, err
}

// PostReply replies to a thread as the bot account.
func (c *Client) PostReply(ctx context.Context, threadID openapi_types.UUID, content string) (*api.EventThreadReply, error) {
	var out *api.EventThreadReply
	err := c.withAuth(ctx, func() (int, error) {
		res, err := c.api.CreateEventThreadReplyWithResponse(ctx, threadID, api.EventThreadInput{Content: content})
		if err != nil {
			return 0, err
		}
		if res.JSON201 == nil {
			return res.StatusCode(), &StatusError{Op: "create reply", Status: res.StatusCode(), Body: string(res.Body)}
		}
		out = res.JSON201
		return res.StatusCode(), nil
	})
	return out, err
}

// ReportThread reports a thread to the admins as the bot account.
func (c *Client) ReportThread(ctx context.Context, threadID openapi_types.UUID, reason api.ContentReportReason, note string) error {
	return c.withAuth(ctx, func() (int, error) {
		res, err := c.api.ReportEventThreadWithResponse(ctx, threadID, api.ContentReportInput{Reason: reason, Note: &note})
		if err != nil {
			return 0, err
		}
		if res.StatusCode() != http.StatusNoContent {
			return res.StatusCode(), &StatusError{Op: "report thread", Status: res.StatusCode(), Body: string(res.Body)}
		}
		return res.StatusCode(), nil
	})
}

// ReportReply reports a reply to the admins as the bot account.
func (c *Client) ReportReply(ctx context.Context, replyID openapi_types.UUID, reason api.ContentReportReason, note string) error {
	return c.withAuth(ctx, func() (int, error) {
		res, err := c.api.ReportEventThreadReplyWithResponse(ctx, replyID, api.ContentReportInput{Reason: reason, Note: &note})
		if err != nil {
			return 0, err
		}
		if res.StatusCode() != http.StatusNoContent {
			return res.StatusCode(), &StatusError{Op: "report reply", Status: res.StatusCode(), Body: string(res.Body)}
		}
		return res.StatusCode(), nil
	})
}
