package service

import (
	"context"
	"errors"
	"sort"
	"time"

	"eventer-map-backend/internal/repository"
	"github.com/google/uuid"
)

const (
	recapMinYear = 2000
	recapMaxYear = 2100
	recapTopN    = 5
)

// ErrInvalidRecapYear is returned when the requested recap year is out of range.
var ErrInvalidRecapYear = errors.New("invalid recap year")

// recapLocation fixes year boundaries to Japan time (no DST), matching daily_visits.
var recapLocation = time.FixedZone("JST", 9*60*60)

type RecapCount struct {
	ID    uuid.UUID
	Name  string
	Count int
}

type RecapRegionCount struct {
	PrefectureCode int
	Count          int
}

type RecapTimelineEvent struct {
	EventID   uuid.UUID
	Title     string
	StartTime time.Time
	VenueID   uuid.NullUUID
	VenueName string
	Latitude  float64
	Longitude float64
	HasCoords bool
}

type UserRecap struct {
	Year          int
	EventCount    int
	VenueCount    int
	RegionCount   int
	ArtistCount   int
	MonthlyCounts [12]int
	TopVenues     []RecapCount
	TopRegions    []RecapRegionCount
	TopArtists    []RecapCount
	Timeline      []RecapTimelineEvent
}

// CurrentRecapYear returns the current year in Japan time.
func CurrentRecapYear(now time.Time) int {
	return now.In(recapLocation).Year()
}

// GetRecap summarizes the events the user attended (status=2) during the given year in Japan time.
func (s *UserService) GetRecap(ctx context.Context, userID uuid.UUID, year int) (UserRecap, error) {
	if year < recapMinYear || year > recapMaxYear {
		return UserRecap{}, ErrInvalidRecapYear
	}
	start := time.Date(year, time.January, 1, 0, 0, 0, 0, recapLocation)
	end := start.AddDate(1, 0, 0)

	events, err := s.repo.ListUserAttendedEventsInRange(ctx, repository.ListUserAttendedEventsInRangeParams{
		UserID: userID, RangeStart: start, RangeEnd: end,
	})
	if err != nil {
		return UserRecap{}, err
	}
	artists, err := s.repo.ListUserAttendedArtistCountsInRange(ctx, repository.ListUserAttendedArtistCountsInRangeParams{
		UserID: userID, RangeStart: start, RangeEnd: end,
	})
	if err != nil {
		return UserRecap{}, err
	}

	recap := UserRecap{
		Year:        year,
		EventCount:  len(events),
		ArtistCount: len(artists),
		Timeline:    make([]RecapTimelineEvent, 0, len(events)),
	}

	venueCounts := map[uuid.UUID]*RecapCount{}
	var venueOrder []*RecapCount
	regionCounts := map[int]int{}
	for _, e := range events {
		recap.MonthlyCounts[e.StartTime.In(recapLocation).Month()-1]++

		item := RecapTimelineEvent{EventID: e.ID, Title: e.Title, StartTime: e.StartTime, VenueID: e.VenueID}
		if e.VenueID.Valid {
			item.VenueName = e.VenueName.String
			item.HasCoords = e.VenueLatitude.Valid && e.VenueLongitude.Valid
			item.Latitude = e.VenueLatitude.Float64
			item.Longitude = e.VenueLongitude.Float64

			vc, ok := venueCounts[e.VenueID.UUID]
			if !ok {
				vc = &RecapCount{ID: e.VenueID.UUID, Name: e.VenueName.String}
				venueCounts[e.VenueID.UUID] = vc
				venueOrder = append(venueOrder, vc)
			}
			vc.Count++

			if code := prefectureCodeFromAddress(e.VenueAddress.String); code > 0 {
				regionCounts[code]++
			}
		}
		recap.Timeline = append(recap.Timeline, item)
	}

	recap.VenueCount = len(venueOrder)
	// Stable sort keeps first-visited venues ahead on ties.
	sort.SliceStable(venueOrder, func(i, j int) bool { return venueOrder[i].Count > venueOrder[j].Count })
	for _, vc := range venueOrder[:min(recapTopN, len(venueOrder))] {
		recap.TopVenues = append(recap.TopVenues, *vc)
	}

	recap.RegionCount = len(regionCounts)
	for code, count := range regionCounts {
		recap.TopRegions = append(recap.TopRegions, RecapRegionCount{PrefectureCode: code, Count: count})
	}
	sort.Slice(recap.TopRegions, func(i, j int) bool {
		a, b := recap.TopRegions[i], recap.TopRegions[j]
		if a.Count != b.Count {
			return a.Count > b.Count
		}
		return a.PrefectureCode < b.PrefectureCode
	})
	recap.TopRegions = recap.TopRegions[:min(recapTopN, len(recap.TopRegions))]

	for _, a := range artists[:min(recapTopN, len(artists))] {
		recap.TopArtists = append(recap.TopArtists, RecapCount{ID: a.ID, Name: a.OfficialName, Count: int(a.EventCount)})
	}

	return recap, nil
}
