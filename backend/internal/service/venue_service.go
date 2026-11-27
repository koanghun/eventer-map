package service

import (
	"context"
	"database/sql"
	"strings"

	"eventer-map-backend/internal/repository"
	"github.com/google/uuid"
)

const (
	DefaultVenueSearchLimit int32 = 10
	MaxVenueSearchLimit     int32 = 20
)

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

var likeEscaper = strings.NewReplacer(`%`, `\%`, `_`, `\_`)

type VenueService struct {
	repo *repository.Queries
}

func NewVenueService(repo *repository.Queries) *VenueService {
	return &VenueService{repo: repo}
}

func (s *VenueService) SearchVenues(ctx context.Context, query string, limit int32) ([]repository.SearchVenuesRow, error) {
	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		return []repository.SearchVenuesRow{}, nil
	}

	if limit <= 0 {
		limit = DefaultVenueSearchLimit
	} else if limit > MaxVenueSearchLimit {
		limit = MaxVenueSearchLimit
	}

	return s.repo.SearchVenues(ctx, repository.SearchVenuesParams{
		Query: likeEscaper.Replace(trimmed),
		Limit: limit,
	})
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

	params := repository.CreateVenueParams{
		OfficialName: strings.TrimSpace(input.OfficialName),
		GoogleMapID:  strings.TrimSpace(input.GoogleMapID),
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

	venue, err := s.repo.CreateVenue(ctx, params)
	if err != nil {
		return nil, err
	}
	return &venue, nil
}

func (s *VenueService) GetVenue(ctx context.Context, id uuid.UUID) (*repository.Venue, error) {
	venue, err := s.repo.GetVenue(ctx, id)
	if err != nil {
		return nil, err
	}
	return &venue, nil
}

func (s *VenueService) UpdateVenue(ctx context.Context, venueID uuid.UUID, input CreateVenueInput) (*repository.Venue, error) {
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

	params := repository.UpdateVenueParams{
		ID:           venueID,
		OfficialName: sql.NullString{String: strings.TrimSpace(input.OfficialName), Valid: strings.TrimSpace(input.OfficialName) != ""},
		GoogleMapID:  sql.NullString{String: strings.TrimSpace(input.GoogleMapID), Valid: strings.TrimSpace(input.GoogleMapID) != ""},
		Address:      sql.NullString{String: strings.TrimSpace(input.Address), Valid: strings.TrimSpace(input.Address) != ""},
		Latitude:     sql.NullFloat64{Float64: input.Latitude, Valid: true},
		Longitude:    sql.NullFloat64{Float64: input.Longitude, Valid: true},
		RelatedLinks: input.RelatedLinks,
	}
	if input.Capacity != nil && *input.Capacity > 0 {
		params.Capacity = sql.NullInt32{Int32: *input.Capacity, Valid: true}
	}

	updated, err := s.repo.UpdateVenue(ctx, params)
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

func (s *VenueService) DeleteVenue(ctx context.Context, venueID, userID uuid.UUID) error {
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
	return s.repo.DeleteVenue(ctx, venueID)
}

func (s *VenueService) ApproveVenue(ctx context.Context, venueID, userID uuid.UUID) (*repository.Venue, error) {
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
