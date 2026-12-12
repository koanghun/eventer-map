package service

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"time"

	"eventer-map-backend/internal/repository"

	"github.com/google/uuid"
)

// The mascot's pace on the map. It replaces a daily thread cap: the bot writes one thread per stay,
// so a trip plus a stay is the shortest time between two of its threads.
const (
	mascotSpeedKmh  = 80.0
	mascotMinTravel = time.Hour
	mascotMaxTravel = 8 * time.Hour
	MascotMinStay   = time.Hour
)

// Tokyo Station, where the mascot sets out on its first trip.
const (
	mascotHomeLat = 35.681236
	mascotHomeLng = 139.767125
)

var (
	ErrMascotOnly               = errors.New("only the mascot bot can do this")
	ErrMascotBusy               = errors.New("the mascot is still traveling or has just arrived")
	ErrMascotNotAtEvent         = errors.New("the mascot has not arrived at this event")
	ErrMascotInvalidDestination = errors.New("the mascot cannot travel to this event")
)

// MascotLocation is the mascot's latest trip; EventID is nil once the event has ended or is gone.
type MascotLocation struct {
	FromLat, FromLng float64
	ToLat, ToLng     float64
	DepartedAt       time.Time
	ArrivesAt        time.Time
	EventID          *uuid.UUID
	EventTitle       string
	DisplayName      string
	ProfileImageURL  string // empty when the bot has no avatar
}

// Mascot is who the mascot is and whether the bot is running now.
type Mascot struct {
	DisplayName     string
	ProfileImageURL string // empty when the bot has no avatar
	IsActive        bool
}

type MascotService struct {
	repo Store
}

func NewMascotService(repo Store) *MascotService {
	return &MascotService{repo: repo}
}

// Location returns where the mascot is, or nil when there is nothing to show.
func (s *MascotService) Location(ctx context.Context) (*MascotLocation, error) {
	row, err := s.repo.GetMascotLocation(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	loc := &MascotLocation{
		FromLat: row.FromLatitude, FromLng: row.FromLongitude, ToLat: row.ToLatitude, ToLng: row.ToLongitude,
		DepartedAt: row.DepartedAt, ArrivesAt: row.ArrivesAt, EventTitle: row.EventTitle,
		DisplayName: row.DisplayName, ProfileImageURL: row.ProfileImageUrl,
	}
	if row.EventID.Valid {
		loc.EventID = &row.EventID.UUID
	}
	return loc, nil
}

// Mascot returns the mascot, or nil when no bot has ever sent a heartbeat.
func (s *MascotService) Mascot(ctx context.Context) (*Mascot, error) {
	row, err := s.repo.GetMascot(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &Mascot{DisplayName: row.DisplayName, ProfileImageURL: row.ProfileImageUrl, IsActive: row.IsActive}, nil
}

// Heartbeat records that the bot is running.
func (s *MascotService) Heartbeat(ctx context.Context, userID uuid.UUID) error {
	if _, err := s.activeBot(ctx, userID); err != nil {
		return err
	}
	return s.repo.UpsertMascotHeartbeat(ctx, userID)
}

func (s *MascotService) activeBot(ctx context.Context, userID uuid.UUID) (repository.User, error) {
	user, err := getActiveUser(ctx, s.repo, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return user, ErrUserNotFound
	}
	if err != nil {
		return user, err
	}
	if user.Role != RoleBot {
		return user, ErrMascotOnly
	}
	return user, nil
}

// Depart sends the mascot to an event's venue. The arrival time comes from the distance, never from the bot.
func (s *MascotService) Depart(ctx context.Context, userID, eventID uuid.UUID) (*MascotLocation, error) {
	user, err := s.activeBot(ctx, userID)
	if err != nil {
		return nil, err
	}

	event, err := s.repo.GetEvent(ctx, eventID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrEventNotFound
	}
	if err != nil {
		return nil, err
	}
	if event.Status != "APPROVED" || !event.VenueID.Valid {
		return nil, ErrMascotInvalidDestination
	}
	venue, err := s.repo.GetVenue(ctx, event.VenueID.UUID)
	if err != nil {
		return nil, err
	}

	var loc *MascotLocation
	err = s.repo.InTx(ctx, func(q repository.Querier) error {
		now := time.Now()
		fromLat, fromLng := mascotHomeLat, mascotHomeLng
		prev, err := q.GetMascotLocationForUpdate(ctx, userID)
		switch {
		case errors.Is(err, sql.ErrNoRows):
		case err != nil:
			return err
		case now.Before(prev.ArrivesAt.Add(MascotMinStay)):
			return ErrMascotBusy
		default:
			fromLat, fromLng = prev.ToLatitude, prev.ToLongitude
		}
		arrives := now.Add(mascotTravelTime(fromLat, fromLng, venue.Latitude, venue.Longitude))
		// Its thread says it wants to go, so arriving after the start would leave it nothing to write.
		if !event.StartTime.After(arrives) {
			return ErrMascotInvalidDestination
		}
		loc = &MascotLocation{
			FromLat: fromLat, FromLng: fromLng, ToLat: venue.Latitude, ToLng: venue.Longitude,
			DepartedAt: now, ArrivesAt: arrives, EventID: &event.ID, EventTitle: event.Title,
			DisplayName: user.DisplayName, ProfileImageURL: user.ProfileImageUrl.String,
		}
		return q.UpsertMascotLocation(ctx, repository.UpsertMascotLocationParams{
			UserID:        userID,
			EventID:       uuid.NullUUID{UUID: event.ID, Valid: true},
			FromLatitude:  fromLat,
			FromLongitude: fromLng,
			ToLatitude:    venue.Latitude,
			ToLongitude:   venue.Longitude,
			DepartedAt:    now,
			ArrivesAt:     arrives,
		})
	})
	if err != nil {
		return nil, err
	}
	return loc, nil
}

// claimMascotThread uses up the bot's one thread for this stay, allowed only at the event it has arrived at.
func claimMascotThread(ctx context.Context, q repository.Querier, botID, eventID uuid.UUID) error {
	stay, err := lockMascotStay(ctx, q, botID, eventID)
	if err != nil {
		return err
	}
	if stay.ThreadPostedAt.Valid {
		return ErrBotRateLimited
	}
	return q.MarkMascotThreadPosted(ctx, botID)
}

// claimMascotUltraOrange uses up the bot's one boost for this stay, under the same rules as its thread.
func claimMascotUltraOrange(ctx context.Context, q repository.Querier, botID, eventID uuid.UUID) error {
	stay, err := lockMascotStay(ctx, q, botID, eventID)
	if err != nil {
		return err
	}
	if stay.UltraOrangeUsedAt.Valid {
		return ErrBotRateLimited
	}
	return q.MarkMascotUltraOrangeUsed(ctx, botID)
}

// lockMascotStay returns the bot's stay at the event, or ErrMascotNotAtEvent if it has not arrived there.
// It locks the bot's location so that concurrent claims cannot both pass.
func lockMascotStay(ctx context.Context, q repository.Querier, botID, eventID uuid.UUID) (repository.MascotLocation, error) {
	loc, err := q.GetMascotLocationForUpdate(ctx, botID)
	if errors.Is(err, sql.ErrNoRows) {
		return loc, ErrMascotNotAtEvent
	}
	if err != nil {
		return loc, err
	}
	if !loc.EventID.Valid || loc.EventID.UUID != eventID || time.Now().Before(loc.ArrivesAt) {
		return loc, ErrMascotNotAtEvent
	}
	return loc, nil
}

// mascotTravelTime is the great-circle distance at the mascot's speed, clamped to the travel bounds.
func mascotTravelTime(lat1, lng1, lat2, lng2 float64) time.Duration {
	const earthRadiusKm = 6371.0
	rad := math.Pi / 180
	dLat, dLng := (lat2-lat1)*rad, (lng2-lng1)*rad
	h := math.Pow(math.Sin(dLat/2), 2) + math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Pow(math.Sin(dLng/2), 2)
	km := 2 * earthRadiusKm * math.Asin(math.Min(1, math.Sqrt(h)))
	d := time.Duration(km / mascotSpeedKmh * float64(time.Hour))
	return min(max(d, mascotMinTravel), mascotMaxTravel)
}
