package service

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"unicode"

	"eventer-map-backend/internal/repository"
	"github.com/google/uuid"
	"golang.org/x/text/unicode/norm"
)

const (
	DefaultVenueSearchLimit int32 = 10
	MaxVenueSearchLimit     int32 = 20

	DefaultNearbyVenueRadiusMeters       = 100
	MaxNearbyVenueRadiusMeters           = 1000
	DefaultNearbyVenueLimit        int32 = 5
	MaxNearbyVenueLimit            int32 = 20
)

var (
	ErrVenueAlreadyExists = errors.New("venue already exists")
	ErrVenueNameRequired  = errors.New("venue official name is required")
)

type VenueAlreadyExistsError struct {
	ExistingVenue repository.Venue
}

func (e *VenueAlreadyExistsError) Error() string {
	return ErrVenueAlreadyExists.Error()
}

func (e *VenueAlreadyExistsError) Unwrap() error {
	return ErrVenueAlreadyExists
}

type CreateVenueInput struct {
	OfficialName string
	GoogleMapID  string
	Address      string
	Latitude     float64
	Longitude    float64
	RelatedLinks []string
	Capacity     *int32
	AuthorID     uuid.UUID
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func normalizeVenueName(s string) string {
	normalized := strings.ToLower(norm.NFKC.String(s))
	var b strings.Builder
	b.Grow(len(normalized))
	for _, r := range normalized {
		if !unicode.IsSpace(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

type VenueService struct {
	repo Store
}

func NewVenueService(repo Store) *VenueService {
	return &VenueService{repo: repo}
}

func (s *VenueService) SearchVenues(ctx context.Context, query string, limit int32) ([]repository.SearchVenuesRow, error) {
	normalized := normalizeVenueName(query)
	if normalized == "" {
		return []repository.SearchVenuesRow{}, nil
	}

	if limit <= 0 {
		limit = DefaultVenueSearchLimit
	} else if limit > MaxVenueSearchLimit {
		limit = MaxVenueSearchLimit
	}

	return s.repo.SearchVenues(ctx, repository.SearchVenuesParams{
		Query: strings.TrimSpace(query),
		Limit: limit,
	})
}

// ListNearbyVenues returns non-rejected venues within radiusMeters of the point, nearest first.
// Callers validate the coordinates and radius; limit <= 0 means the default and is capped.
func (s *VenueService) ListNearbyVenues(ctx context.Context, lat, lng float64, radiusMeters int, limit int32) ([]repository.ListNearbyVenuesRow, error) {
	if limit <= 0 {
		limit = DefaultNearbyVenueLimit
	} else if limit > MaxNearbyVenueLimit {
		limit = MaxNearbyVenueLimit
	}

	return s.repo.ListNearbyVenues(ctx, repository.ListNearbyVenuesParams{
		Latitude:     lat,
		Longitude:    lng,
		RadiusMeters: float64(radiusMeters),
		Limit:        limit,
	})
}

// lockAndEnsureNoVenueCollision serializes registrations of the same name/googleMapID with
// transaction-scoped advisory locks, then returns VenueAlreadyExistsError when another non-rejected
// venue (excluding excludeID) has the same normalized officialName or the same non-empty googleMapID.
// Pass "" to skip a key. Must run inside a transaction for the lock to cover the subsequent write.
func lockAndEnsureNoVenueCollision(ctx context.Context, q repository.Querier, excludeID uuid.NullUUID, officialName, googleMapID string) error {
	normalizedName := normalizeVenueName(officialName)
	if normalizedName == "" && googleMapID == "" {
		return nil
	}
	if normalizedName != "" {
		if err := q.LockVenueRegistration(ctx, "venue:name:"+normalizedName); err != nil {
			return err
		}
	}
	if googleMapID != "" {
		if err := q.LockVenueRegistration(ctx, "venue:gmap:"+googleMapID); err != nil {
			return err
		}
	}
	existing, err := q.FindDuplicateVenue(ctx, repository.FindDuplicateVenueParams{
		ExcludeID:    excludeID,
		OfficialName: officialName,
		GoogleMapID:  googleMapID,
	})
	if err == nil {
		return &VenueAlreadyExistsError{ExistingVenue: existing}
	}
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	return err
}

func (s *VenueService) CreateVenue(ctx context.Context, input CreateVenueInput) (*repository.Venue, error) {
	user, err := getActiveUser(ctx, s.repo, input.AuthorID)
	if err != nil {
		return nil, err
	}
	status := initialEntityStatus(user)

	relatedLinks := input.RelatedLinks
	if relatedLinks == nil {
		relatedLinks = []string{}
	}

	officialName := strings.TrimSpace(input.OfficialName)
	googleMapID := strings.TrimSpace(input.GoogleMapID)
	normalizedName := normalizeVenueName(officialName)
	if normalizedName == "" {
		return nil, ErrVenueNameRequired
	}

	params := repository.CreateVenueParams{
		OfficialName: officialName,
		GoogleMapID:  googleMapID,
		Address:      strings.TrimSpace(input.Address),
		Latitude:     input.Latitude,
		Longitude:    input.Longitude,
		RelatedLinks: relatedLinks,
		Status:       status,
		AuthorID:     uuid.NullUUID{UUID: input.AuthorID, Valid: input.AuthorID != uuid.Nil},
	}

	if input.Capacity != nil && *input.Capacity > 0 {
		params.Capacity = sql.NullInt32{Int32: *input.Capacity, Valid: true}
	}

	var venue repository.Venue
	err = s.repo.InTx(ctx, func(q repository.Querier) error {
		if err := lockAndEnsureNoVenueCollision(ctx, q, uuid.NullUUID{}, officialName, googleMapID); err != nil {
			return err
		}

		created, err := q.CreateVenue(ctx, params)
		if err != nil {
			return err
		}
		venue = created
		return awardPoints(ctx, q, input.AuthorID, PointCreateVenue, created.ID)
	})
	if err != nil {
		return nil, err
	}
	return &venue, nil
}

func (s *VenueService) GetVenue(ctx context.Context, id uuid.UUID) (_ *repository.Venue, retErr error) {
	defer translateNotFound(&retErr)
	venue, err := s.repo.GetVenue(ctx, id)
	if err != nil {
		return nil, err
	}
	return &venue, nil
}

func (s *VenueService) UpdateVenue(ctx context.Context, venueID uuid.UUID, input CreateVenueInput) (_ *repository.Venue, retErr error) {
	defer translateNotFound(&retErr)
	user, err := getActiveUser(ctx, s.repo, input.AuthorID)
	if err != nil {
		return nil, err
	}
	venue, err := s.repo.GetVenue(ctx, venueID)
	if err != nil {
		return nil, err
	}
	if err := canMutateEntity(user, venue.Status, venue.AuthorID); err != nil {
		return nil, err
	}

	officialName := strings.TrimSpace(input.OfficialName)
	googleMapID := strings.TrimSpace(input.GoogleMapID)
	// Only check keys that actually change so legacy duplicates remain editable.
	checkName, checkGoogleMapID := "", ""
	if officialName != "" && normalizeVenueName(officialName) != normalizeVenueName(venue.OfficialName) {
		checkName = officialName
	}
	if googleMapID != "" && googleMapID != strings.TrimSpace(venue.GoogleMapID) {
		checkGoogleMapID = googleMapID
	}

	params := repository.UpdateVenueParams{
		ID:           venueID,
		OfficialName: sql.NullString{String: officialName, Valid: officialName != ""},
		GoogleMapID:  sql.NullString{String: googleMapID, Valid: googleMapID != ""},
		Address:      sql.NullString{String: strings.TrimSpace(input.Address), Valid: strings.TrimSpace(input.Address) != ""},
		Latitude:     sql.NullFloat64{Float64: input.Latitude, Valid: true},
		Longitude:    sql.NullFloat64{Float64: input.Longitude, Valid: true},
		RelatedLinks: input.RelatedLinks,
	}
	if input.Capacity != nil && *input.Capacity > 0 {
		params.Capacity = sql.NullInt32{Int32: *input.Capacity, Valid: true}
	}

	var updated repository.Venue
	err = s.repo.InTx(ctx, func(q repository.Querier) error {
		if err := lockAndEnsureNoVenueCollision(ctx, q, uuid.NullUUID{UUID: venueID, Valid: true}, checkName, checkGoogleMapID); err != nil {
			return err
		}

		u, err := q.UpdateVenue(ctx, params)
		if err != nil {
			return err
		}
		updated = u
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

func (s *VenueService) DeleteVenue(ctx context.Context, venueID, userID uuid.UUID) (retErr error) {
	defer translateNotFound(&retErr)
	user, err := getActiveUser(ctx, s.repo, userID)
	if err != nil {
		return err
	}
	venue, err := s.repo.GetVenue(ctx, venueID)
	if err != nil {
		return err
	}
	if err := canMutateEntity(user, venue.Status, venue.AuthorID); err != nil {
		return err
	}
	inUse, err := s.repo.CheckVenueInEvent(ctx, uuid.NullUUID{UUID: venueID, Valid: true})
	if err != nil {
		return err
	}
	if inUse {
		return ErrEntityInUse
	}
	return s.repo.InTx(ctx, func(q repository.Querier) error {
		if err := q.DeleteVenue(ctx, venueID); err != nil {
			return err
		}
		return revokeTargetPoints(ctx, q, PointCreateVenue, venueID)
	})
}

func (s *VenueService) ApproveVenue(ctx context.Context, venueID, userID uuid.UUID) (_ *repository.Venue, retErr error) {
	defer translateNotFound(&retErr)
	user, err := getActiveUser(ctx, s.repo, userID)
	if err != nil {
		return nil, err
	}
	if user.Role != "ADMIN" {
		return nil, ErrForbidden
	}
	approved, err := s.repo.ApproveVenue(ctx, venueID)
	if err != nil {
		return nil, err
	}
	return &approved, nil
}
