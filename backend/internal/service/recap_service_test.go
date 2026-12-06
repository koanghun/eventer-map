package service

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"eventer-map-backend/internal/repository"

	"github.com/google/uuid"
)

type fakeRecapRepo struct {
	userRepository
	events  []repository.ListUserAttendedEventsInRangeRow
	artists []repository.ListUserAttendedArtistCountsInRangeRow
	gotArgs repository.ListUserAttendedEventsInRangeParams
}

func (f *fakeRecapRepo) ListUserAttendedEventsInRange(_ context.Context, arg repository.ListUserAttendedEventsInRangeParams) ([]repository.ListUserAttendedEventsInRangeRow, error) {
	f.gotArgs = arg
	return f.events, nil
}

func (f *fakeRecapRepo) ListUserAttendedArtistCountsInRange(context.Context, repository.ListUserAttendedArtistCountsInRangeParams) ([]repository.ListUserAttendedArtistCountsInRangeRow, error) {
	return f.artists, nil
}

func recapEvent(start time.Time, venueID uuid.UUID, venueName, address string) repository.ListUserAttendedEventsInRangeRow {
	return repository.ListUserAttendedEventsInRangeRow{
		ID:             uuid.New(),
		Title:          venueName + " live",
		StartTime:      start,
		VenueID:        uuid.NullUUID{UUID: venueID, Valid: true},
		VenueName:      sql.NullString{String: venueName, Valid: true},
		VenueAddress:   sql.NullString{String: address, Valid: true},
		VenueLatitude:  sql.NullFloat64{Float64: 35, Valid: true},
		VenueLongitude: sql.NullFloat64{Float64: 139, Valid: true},
	}
}

func TestGetRecapAggregatesYearInJapanTime(t *testing.T) {
	budokan, castle, unknown := uuid.New(), uuid.New(), uuid.New()
	// 2025-12-31T15:00Z is 2026-01-01 00:00 JST, so it belongs to January.
	newYear := time.Date(2025, 12, 31, 15, 0, 0, 0, time.UTC)
	repo := &fakeRecapRepo{
		events: []repository.ListUserAttendedEventsInRangeRow{
			recapEvent(newYear, castle, "Osaka-jo Hall", "Fukushima, Kita Ward, Osaka, Osaka Prefecture, Japan"),
			recapEvent(time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC), budokan, "Nippon Budokan", "日本 東京都 千代田区 北の丸公園"),
			recapEvent(time.Date(2026, 3, 9, 9, 0, 0, 0, time.UTC), budokan, "Nippon Budokan", "日本 東京都 千代田区 北の丸公園"),
			recapEvent(time.Date(2026, 8, 1, 9, 0, 0, 0, time.UTC), unknown, "Somewhere", "Seoul, South Korea"),
			{ID: uuid.New(), Title: "Online", StartTime: time.Date(2026, 12, 31, 14, 0, 0, 0, time.UTC)},
		},
		artists: []repository.ListUserAttendedArtistCountsInRangeRow{
			{ID: uuid.New(), OfficialName: "A", EventCount: 3},
			{ID: uuid.New(), OfficialName: "B", EventCount: 1},
		},
	}

	recap, err := NewUserService(repo).GetRecap(context.Background(), uuid.New(), 2026)
	if err != nil {
		t.Fatalf("GetRecap: %v", err)
	}

	wantStart := time.Date(2026, 1, 1, 0, 0, 0, 0, recapLocation)
	if !repo.gotArgs.RangeStart.Equal(wantStart) || !repo.gotArgs.RangeEnd.Equal(wantStart.AddDate(1, 0, 0)) {
		t.Fatalf("unexpected range %v - %v", repo.gotArgs.RangeStart, repo.gotArgs.RangeEnd)
	}
	if recap.EventCount != 5 || recap.VenueCount != 3 || recap.RegionCount != 2 || recap.ArtistCount != 2 {
		t.Fatalf("unexpected counts: %+v", recap)
	}
	if recap.MonthlyCounts != [12]int{1, 0, 2, 0, 0, 0, 0, 1, 0, 0, 0, 1} {
		t.Fatalf("unexpected monthly counts: %v", recap.MonthlyCounts)
	}
	if len(recap.TopVenues) != 3 || recap.TopVenues[0].ID != budokan || recap.TopVenues[0].Count != 2 || recap.TopVenues[1].ID != castle {
		t.Fatalf("unexpected top venues: %+v", recap.TopVenues)
	}
	if len(recap.TopRegions) != 2 || recap.TopRegions[0] != (RecapRegionCount{13, 2}) || recap.TopRegions[1] != (RecapRegionCount{27, 1}) {
		t.Fatalf("unexpected top regions: %+v", recap.TopRegions)
	}
	if len(recap.TopArtists) != 2 || recap.TopArtists[0].Name != "A" || recap.TopArtists[0].Count != 3 {
		t.Fatalf("unexpected top artists: %+v", recap.TopArtists)
	}
	if len(recap.Timeline) != 5 || !recap.Timeline[0].HasCoords || recap.Timeline[4].HasCoords || recap.Timeline[4].VenueID.Valid {
		t.Fatalf("unexpected timeline: %+v", recap.Timeline)
	}
}

func TestGetRecapLimitsTopListsAndEmptyYear(t *testing.T) {
	repo := &fakeRecapRepo{}
	for i := range 7 {
		repo.events = append(repo.events, recapEvent(time.Date(2026, 5, 1+i, 0, 0, 0, 0, time.UTC), uuid.New(), "V", ""))
		repo.artists = append(repo.artists, repository.ListUserAttendedArtistCountsInRangeRow{ID: uuid.New(), EventCount: 1})
	}
	svc := NewUserService(repo)

	recap, err := svc.GetRecap(context.Background(), uuid.New(), 2026)
	if err != nil {
		t.Fatalf("GetRecap: %v", err)
	}
	if len(recap.TopVenues) != recapTopN || len(recap.TopArtists) != recapTopN || recap.VenueCount != 7 || recap.ArtistCount != 7 {
		t.Fatalf("expected top lists capped at %d: %+v", recapTopN, recap)
	}

	empty, err := NewUserService(&fakeRecapRepo{}).GetRecap(context.Background(), uuid.New(), 2026)
	if err != nil || empty.EventCount != 0 || len(empty.Timeline) != 0 {
		t.Fatalf("unexpected empty recap: %+v, %v", empty, err)
	}
}

func TestGetRecapRejectsOutOfRangeYear(t *testing.T) {
	svc := NewUserService(&fakeRecapRepo{})
	for _, year := range []int{1999, 2101} {
		if _, err := svc.GetRecap(context.Background(), uuid.New(), year); !errors.Is(err, ErrInvalidRecapYear) {
			t.Fatalf("year %d: expected ErrInvalidRecapYear, got %v", year, err)
		}
	}
}

func TestPrefectureCodeFromAddress(t *testing.T) {
	cases := map[string]int{
		"日本 東京都 渋谷区 道玄坂":                     13,
		"北山通, 左京区, 京都市, 京都府, 606-0823, 日本":   26,
		"日本 大阪府 大阪市 福島区":                     27,
		"Fukushima, Kita Ward, Osaka, Japan": 27,
		"Chuo Ward, Ōsaka, Ōsaka Prefecture": 27,
		"1-1 Hakata, Fukuoka, Japan":         40,
		"Narashino, Chiba, Japan":            12,
		"일본 홋카이도 삿포로시":                       1,
		"中国 日本 神奈川县 横滨市":                     14,
		"Seoul, South Korea":                 0,
		"":                                   0,
	}
	for address, want := range cases {
		if got := prefectureCodeFromAddress(address); got != want {
			t.Errorf("prefectureCodeFromAddress(%q) = %d, want %d", address, got, want)
		}
	}
}
