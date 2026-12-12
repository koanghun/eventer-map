package service

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"strings"
	"testing"
	"time"

	"eventer-map-backend/internal/repository"
	"eventer-map-backend/internal/store"

	"github.com/google/uuid"
)

func TestUpdatePendingArtistResetsCreditVotes(t *testing.T) {
	author := repository.User{ID: uuid.New(), Role: "USER"}
	admin := repository.User{ID: uuid.New(), Role: "ADMIN"}
	voterID := uuid.New()

	cases := []struct {
		name         string
		editor       repository.User
		newName      string
		score        int32
		lockedStatus string
		wantReset    bool
		wantErr      error
	}{
		{name: "author edit discards a positive score", editor: author, newName: "B", score: 5, wantReset: true},
		{name: "saving without changes keeps votes", editor: author, newName: "A", score: 5},
		{name: "author edit cannot clear a negative score", editor: author, newName: "B", score: -5},
		{name: "admin edit keeps votes", editor: admin, newName: "B", score: 5},
		{name: "author cannot edit once approved meanwhile", editor: author, newName: "B", score: 5, lockedStatus: "APPROVED", wantErr: ErrForbidden},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			artist := repository.Artist{
				ID: uuid.New(), OfficialName: "A", Gender: "UNKNOWN", Status: "PENDING", CreditScore: c.score, CreditCount: 5,
				AuthorID: uuid.NullUUID{UUID: author.ID, Valid: true},
			}
			var calls []pointCall
			var reset, updated bool
			db := newPointStubDB(&calls, &stubTxState{}, func(query string, _ []driver.NamedValue) (driver.Rows, error) {
				switch {
				case strings.Contains(query, "name: GetUserByID"):
					return userStubRows(c.editor), nil
				case strings.Contains(query, "name: GetArtist :one"):
					return artistStubRows(artist), nil
				case strings.Contains(query, "name: GetArtistForUpdate"):
					locked := artist
					if c.lockedStatus != "" {
						locked.Status = c.lockedStatus
					}
					return artistStubRows(locked), nil
				case strings.Contains(query, "name: UpdateArtist"):
					updated = true
					after := artist
					after.OfficialName = c.newName
					return artistStubRows(after), nil
				case strings.Contains(query, "name: ResetArtistCreditVotes"):
					reset = true
					return &stubRows{cols: []string{"user_id"}, data: [][]driver.Value{{voterID.String()}}}, nil
				}
				return &stubRows{}, nil
			})
			defer db.Close()

			got, err := NewArtistService(store.New(db), nil).UpdateArtist(context.Background(), artist.ID, CreateArtistInput{
				OfficialName: c.newName, AuthorID: c.editor.ID,
			})
			if !errors.Is(err, c.wantErr) {
				t.Fatalf("err = %v, want %v", err, c.wantErr)
			}
			if c.wantErr != nil {
				if updated || reset {
					t.Fatalf("rejected edit must not write: updated=%v reset=%v", updated, reset)
				}
				return
			}
			if reset != c.wantReset {
				t.Fatalf("reset = %v, want %v", reset, c.wantReset)
			}
			if !c.wantReset {
				if got.CreditScore != c.score || len(calls) != 0 {
					t.Fatalf("votes must be untouched: score=%d calls=%+v", got.CreditScore, calls)
				}
				return
			}
			if got.CreditScore != 0 || got.CreditCount != 0 {
				t.Fatalf("response must show the reset score, got %d (%d votes)", got.CreditScore, got.CreditCount)
			}
			expectSinglePointCall(t, calls, revokeCall(PointVoteCredit, voterID))
		})
	}
}

func TestEventContentChanged(t *testing.T) {
	a1, a2 := uuid.New(), uuid.New()
	start := time.Date(2026, 12, 20, 18, 0, 0, 0, time.FixedZone("JST", 9*3600))
	base := repository.Event{Title: "Show", StartTime: start, EndTime: start.Add(time.Hour), Category: "OTHER"}
	artists := []repository.Artist{{ID: a1}, {ID: a2}}

	same := base
	same.StartTime = start.UTC()
	same.RelatedLinks = []string{}
	if eventContentChanged(base, same, artists, []uuid.UUID{a2, a1, a1, uuid.Nil}) {
		t.Fatal("time zone, artist order and empty links must not count as a change")
	}

	edits := map[string]func(*repository.Event){
		"title":    func(e *repository.Event) { e.Title = "Other" },
		"venue":    func(e *repository.Event) { e.VenueID = uuid.NullUUID{UUID: uuid.New(), Valid: true} },
		"opening":  func(e *repository.Event) { e.OpeningTime = sql.NullTime{Time: start, Valid: true} },
		"start":    func(e *repository.Event) { e.StartTime = start.Add(time.Minute) },
		"end":      func(e *repository.Event) { e.EndTime = start.Add(2 * time.Hour) },
		"links":    func(e *repository.Event) { e.RelatedLinks = []string{"https://example.com"} },
		"category": func(e *repository.Event) { e.Category = "LIVE" },
	}
	for name, edit := range edits {
		after := base
		edit(&after)
		if !eventContentChanged(base, after, artists, []uuid.UUID{a1, a2}) {
			t.Errorf("%s change not detected", name)
		}
	}
	for name, ids := range map[string][]uuid.UUID{"removed": {a1}, "replaced": {a1, uuid.New()}, "added": {a1, a2, uuid.New()}} {
		if !eventContentChanged(base, base, artists, ids) {
			t.Errorf("artist %s not detected", name)
		}
	}
}
