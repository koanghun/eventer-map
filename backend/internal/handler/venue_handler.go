package handler

import (
	"errors"
	"log"
	"math"
	"net/http"
	"strings"

	"eventer-map-backend/internal/repository"
	"eventer-map-backend/internal/service"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

func respondVenueConflict(w http.ResponseWriter, existing repository.Venue) {
	RespondJSON(w, http.StatusConflict, VenueConflictError{
		Error: "Venue already exists",
		Code:  "VENUE_ALREADY_EXISTS",
		ExistingVenue: mapVenueSummary(
			existing.ID, existing.OfficialName, existing.Address, existing.Latitude, existing.Longitude,
			existing.RatingSum, existing.RatingCount, existing.Status,
		),
	})
}

func mapRepositoryVenue(v *repository.Venue) Venue {
	id := openapi_types.UUID(v.ID)
	name := v.OfficialName
	addr := v.Address
	lat := v.Latitude
	lng := v.Longitude
	st := VenueStatus(v.Status)
	ratingCount := int(v.RatingCount)

	var capacity *int
	if v.Capacity.Valid {
		c := int(v.Capacity.Int32)
		capacity = &c
	}

	var links *[]string
	if len(v.RelatedLinks) > 0 {
		l := v.RelatedLinks
		links = &l
	}

	creditScore := int(v.CreditScore)
	creditCount := int(v.CreditCount)

	return Venue{
		Id:              &id,
		OfficialName:    &name,
		EnglishName:     nullableNonEmptyStringPtr(v.EnglishName),
		Address:         &addr,
		Latitude:        &lat,
		Longitude:       &lng,
		RelatedLinks:    links,
		Capacity:        capacity,
		Rating:          averageRating(v.RatingSum, v.RatingCount),
		RatingCount:     &ratingCount,
		Status:          &st,
		AuthorId:        nullableUUIDPtr(v.AuthorID),
		CreditScore:     &creditScore,
		CreditCount:     &creditCount,
		HighCreditSince: nullableTimePtr(v.HighCreditSince),
		LowCreditSince:  nullableTimePtr(v.LowCreditSince),
	}
}

// PostVenues implements the POST /venues endpoint
func (s *Server) PostVenues(w http.ResponseWriter, r *http.Request) {
	myID, ok := requireUserID(w, r)
	if !ok {
		return
	}

	var req VenueInput
	if err := ParseJSON(r, &req); err != nil {
		RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	officialName := strings.TrimSpace(req.OfficialName)
	if officialName == "" {
		RespondError(w, http.StatusBadRequest, "officialName is required")
		return
	}
	if req.Latitude < -90 || req.Latitude > 90 || req.Longitude < -180 || req.Longitude > 180 {
		RespondError(w, http.StatusBadRequest, "valid latitude and longitude are required")
		return
	}

	input := service.CreateVenueInput{
		OfficialName: officialName,
		EnglishName:  req.EnglishName,
		Latitude:     req.Latitude,
		Longitude:    req.Longitude,
		AuthorID:     myID,
	}
	if req.Address != nil {
		input.Address = strings.TrimSpace(*req.Address)
	}
	if req.RelatedLinks != nil {
		cleaned := make([]string, 0, len(*req.RelatedLinks))
		for _, link := range *req.RelatedLinks {
			if trimmed := strings.TrimSpace(link); trimmed != "" {
				cleaned = append(cleaned, trimmed)
			}
		}
		input.RelatedLinks = cleaned
	}
	if req.Capacity != nil && *req.Capacity > 0 {
		capInt32 := int32(*req.Capacity)
		input.Capacity = &capInt32
	}

	created, err := s.services.Venue.CreateVenue(r.Context(), input)
	if err != nil {
		if errors.Is(err, service.ErrBotNotAllowed) {
			RespondErrorCode(w, http.StatusForbidden, "BOT_NOT_ALLOWED", err.Error())
			return
		}
		if errors.Is(err, service.ErrUserBanned) {
			RespondError(w, http.StatusForbidden, "User is banned")
			return
		}
		var dupErr *service.VenueAlreadyExistsError
		if errors.As(err, &dupErr) {
			respondVenueConflict(w, dupErr.ExistingVenue)
			return
		}
		if errors.Is(err, service.ErrVenueNameRequired) {
			RespondError(w, http.StatusBadRequest, "officialName is required")
			return
		}
		log.Printf("[PostVenues] CreateVenue error (officialName=%q, authorID=%s): %v", input.OfficialName, input.AuthorID, err)
		RespondError(w, http.StatusInternalServerError, "Failed to create venue")
		return
	}

	RespondJSON(w, http.StatusCreated, mapRepositoryVenue(created))
}

// GetVenuesSearch implements the GET /venues/search endpoint
func (s *Server) GetVenuesSearch(w http.ResponseWriter, r *http.Request, params GetVenuesSearchParams) {
	limit, _ := parseLimitOffset(params.Limit, nil, service.DefaultVenueSearchLimit)

	rows, err := s.services.Venue.SearchVenues(r.Context(), params.Query, limit)
	if err != nil {
		log.Printf("[GetVenuesSearch] SearchVenues error (query=%q): %v", params.Query, err)
		RespondError(w, http.StatusInternalServerError, "Failed to search venues")
		return
	}

	summaries := make([]VenueSummary, 0, len(rows))
	for _, row := range rows {
		summary := mapVenueSummary(
			row.ID, row.OfficialName, row.Address, row.Latitude, row.Longitude,
			row.RatingSum, row.RatingCount, row.Status,
		)
		summary.EnglishName = nullableNonEmptyStringPtr(row.EnglishName)
		summaries = append(summaries, summary)
	}

	RespondJSON(w, http.StatusOK, summaries)
}

// GetVenuesNearby implements the GET /venues/nearby endpoint
func (s *Server) GetVenuesNearby(w http.ResponseWriter, r *http.Request, params GetVenuesNearbyParams) {
	lat, lng := params.Latitude, params.Longitude
	if math.IsNaN(lat) || math.IsNaN(lng) || lat < -90 || lat > 90 || lng < -180 || lng > 180 {
		RespondError(w, http.StatusBadRequest, "latitude must be within [-90, 90] and longitude within [-180, 180]")
		return
	}
	radius := service.DefaultNearbyVenueRadiusMeters
	if params.RadiusMeters != nil {
		radius = *params.RadiusMeters
		if radius < 1 || radius > service.MaxNearbyVenueRadiusMeters {
			RespondError(w, http.StatusBadRequest, "radiusMeters must be within [1, 1000]")
			return
		}
	}
	limit, _ := parseLimitOffset(params.Limit, nil, service.DefaultNearbyVenueLimit)

	rows, err := s.services.Venue.ListNearbyVenues(r.Context(), lat, lng, radius, limit)
	if err != nil {
		log.Printf("[GetVenuesNearby] ListNearbyVenues error: %v", err)
		RespondError(w, http.StatusInternalServerError, "Failed to list nearby venues")
		return
	}

	venues := make([]NearbyVenue, 0, len(rows))
	for _, row := range rows {
		summary := mapVenueSummary(
			row.ID, row.OfficialName, row.Address, row.Latitude, row.Longitude,
			row.RatingSum, row.RatingCount, row.Status,
		)
		st := NearbyVenueStatus(*summary.Status)
		venues = append(venues, NearbyVenue{
			Id:             summary.Id,
			OfficialName:   summary.OfficialName,
			Address:        summary.Address,
			Latitude:       summary.Latitude,
			Longitude:      summary.Longitude,
			Rating:         summary.Rating,
			Status:         &st,
			DistanceMeters: row.DistanceMeters,
		})
	}

	RespondJSON(w, http.StatusOK, venues)
}

// GetVenuesVenueId implements the GET /venues/{venueId} endpoint
func (s *Server) GetVenuesVenueId(w http.ResponseWriter, r *http.Request, venueId uuid.UUID) {
	if s.services.Credit != nil {
		s.services.Credit.MaybeProcessSustainedLifecycle(r.Context())
	}
	venue, err := s.services.Venue.GetVenue(r.Context(), venueId)
	if err != nil {
		if errors.Is(err, service.ErrNotFound) {
			RespondError(w, http.StatusNotFound, "Venue not found")
			return
		}
		log.Printf("[GetVenuesVenueId] error: %v", err)
		RespondError(w, http.StatusInternalServerError, "Failed to get venue")
		return
	}

	resp := mapRepositoryVenue(venue)
	if userID, ok := optionalUserID(r); ok && s.services.Credit != nil {
		myCredit := VenueMyCreditScore(s.services.Credit.GetUserEntityCreditVote(r.Context(), "VENUE", venueId, userID))
		resp.MyCreditScore = &myCredit
	}

	RespondJSON(w, http.StatusOK, resp)
}

// PutVenuesVenueId implements the PUT /venues/{venueId} endpoint
func (s *Server) PutVenuesVenueId(w http.ResponseWriter, r *http.Request, venueId openapi_types.UUID) {
	myID, ok := requireUserID(w, r)
	if !ok {
		return
	}
	var req VenueInput
	if err := ParseJSON(r, &req); err != nil {
		RespondError(w, http.StatusBadRequest, "Invalid JSON payload")
		return
	}
	// latitude/longitude are required; omitted fields decode as 0, so reject (0,0) rather than overwrite with it.
	if (req.Latitude == 0 && req.Longitude == 0) ||
		req.Latitude < -90 || req.Latitude > 90 || req.Longitude < -180 || req.Longitude > 180 {
		RespondError(w, http.StatusBadRequest, "valid latitude and longitude are required")
		return
	}
	input := service.CreateVenueInput{
		OfficialName: strings.TrimSpace(req.OfficialName),
		EnglishName:  req.EnglishName,
		Latitude:     req.Latitude,
		Longitude:    req.Longitude,
		AuthorID:     myID,
	}
	if req.Address != nil {
		input.Address = *req.Address
	}
	if req.RelatedLinks != nil {
		input.RelatedLinks = *req.RelatedLinks
	}
	if req.Capacity != nil {
		capInt32 := int32(*req.Capacity)
		input.Capacity = &capInt32
	}
	updated, err := s.services.Venue.UpdateVenue(r.Context(), uuid.UUID(venueId), input)
	if err != nil {
		var dupErr *service.VenueAlreadyExistsError
		switch {
		case errors.Is(err, service.ErrUserBanned), errors.Is(err, service.ErrForbidden):
			RespondError(w, http.StatusForbidden, err.Error())
		case errors.As(err, &dupErr):
			respondVenueConflict(w, dupErr.ExistingVenue)
		case errors.Is(err, service.ErrNotFound):
			RespondError(w, http.StatusNotFound, "Venue not found")
		default:
			RespondError(w, http.StatusInternalServerError, "Failed to update venue")
		}
		return
	}
	RespondJSON(w, http.StatusOK, mapRepositoryVenue(updated))
}

// DeleteVenuesVenueId implements the DELETE /venues/{venueId} endpoint
func (s *Server) DeleteVenuesVenueId(w http.ResponseWriter, r *http.Request, venueId openapi_types.UUID) {
	myID, ok := requireUserID(w, r)
	if !ok {
		return
	}
	if err := s.services.Venue.DeleteVenue(r.Context(), uuid.UUID(venueId), myID); err != nil {
		switch {
		case errors.Is(err, service.ErrUserBanned), errors.Is(err, service.ErrForbidden):
			RespondError(w, http.StatusForbidden, err.Error())
		case errors.Is(err, service.ErrEntityInUse):
			RespondError(w, http.StatusConflict, err.Error())
		case errors.Is(err, service.ErrNotFound):
			RespondError(w, http.StatusNotFound, "Venue not found")
		default:
			RespondError(w, http.StatusInternalServerError, "Failed to delete venue")
		}
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// PostVenuesVenueIdApprove implements the POST /venues/{venueId}/approve endpoint
func (s *Server) PostVenuesVenueIdApprove(w http.ResponseWriter, r *http.Request, venueId openapi_types.UUID) {
	myID, ok := requireUserID(w, r)
	if !ok {
		return
	}
	approved, err := s.services.Venue.ApproveVenue(r.Context(), uuid.UUID(venueId), myID)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrUserBanned), errors.Is(err, service.ErrForbidden):
			RespondError(w, http.StatusForbidden, err.Error())
		case errors.Is(err, service.ErrNotFound):
			RespondError(w, http.StatusNotFound, "Venue not found")
		default:
			RespondError(w, http.StatusInternalServerError, "Failed to approve venue")
		}
		return
	}
	RespondJSON(w, http.StatusOK, mapRepositoryVenue(approved))
}
