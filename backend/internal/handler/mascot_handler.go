package handler

import (
	"errors"
	"log"
	"net/http"

	"eventer-map-backend/internal/service"
)

func mapMascotLocation(loc service.MascotLocation) MascotLocation {
	out := MascotLocation{
		From:        MapPoint{Latitude: loc.FromLat, Longitude: loc.FromLng},
		To:          MapPoint{Latitude: loc.ToLat, Longitude: loc.ToLng},
		DepartedAt:  loc.DepartedAt,
		ArrivesAt:   loc.ArrivesAt,
		DisplayName: loc.DisplayName,
	}
	if loc.ProfileImageURL != "" {
		out.ProfileImageUrl = &loc.ProfileImageURL
	}
	if loc.EventID != nil {
		out.Event = &MascotEvent{Id: *loc.EventID, Title: loc.EventTitle}
	}
	return out
}

// GetMascotLocation implements GET /mascot/location
func (s *Server) GetMascotLocation(w http.ResponseWriter, r *http.Request) {
	loc, err := s.services.Mascot.Location(r.Context())
	if err != nil {
		log.Printf("[GetMascotLocation] Location error: %v", err)
		RespondError(w, http.StatusInternalServerError, "Failed to get the mascot location")
		return
	}
	var res MascotLocationResponse
	if loc != nil {
		l := mapMascotLocation(*loc)
		res.Location = &l
	}
	RespondJSON(w, http.StatusOK, res)
}

// DepartMascot implements PUT /mascot/destination
func (s *Server) DepartMascot(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}
	var body DepartMascotJSONRequestBody
	if err := ParseJSON(r, &body); err != nil {
		RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	loc, err := s.services.Mascot.Depart(r.Context(), userID, body.EventId)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrUserNotFound):
			RespondError(w, http.StatusUnauthorized, "user not authenticated")
		case errors.Is(err, service.ErrUserBanned), errors.Is(err, service.ErrMascotOnly):
			respondServiceError(w, http.StatusForbidden, err)
		case errors.Is(err, service.ErrEventNotFound):
			RespondError(w, http.StatusNotFound, "Event not found")
		case errors.Is(err, service.ErrMascotInvalidDestination):
			RespondError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, service.ErrMascotBusy):
			RespondErrorCode(w, http.StatusConflict, "MASCOT_BUSY", err.Error())
		default:
			log.Printf("[DepartMascot] Depart error (eventID=%s, userID=%s): %v", body.EventId, userID, err)
			RespondError(w, http.StatusInternalServerError, "Failed to depart")
		}
		return
	}
	RespondJSON(w, http.StatusOK, mapMascotLocation(*loc))
}
