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
	// Only the header status needs this; the map and the bot's trips must keep working without it.
	mascot, err := s.services.Mascot.Mascot(r.Context())
	if err != nil {
		log.Printf("[GetMascotLocation] Mascot error: %v", err)
	}
	var res MascotLocationResponse
	if mascot != nil {
		res.Mascot = &Mascot{DisplayName: mascot.DisplayName, IsActive: mascot.IsActive}
		if mascot.ProfileImageURL != "" {
			res.Mascot.ProfileImageUrl = &mascot.ProfileImageURL
		}
	}
	if loc != nil {
		l := mapMascotLocation(*loc)
		res.Location = &l
	}
	RespondJSON(w, http.StatusOK, res)
}

// SendMascotHeartbeat implements PUT /mascot/heartbeat
func (s *Server) SendMascotHeartbeat(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}
	if err := s.services.Mascot.Heartbeat(r.Context(), userID); err != nil {
		switch {
		case errors.Is(err, service.ErrUserNotFound):
			RespondError(w, http.StatusUnauthorized, "user not authenticated")
		case errors.Is(err, service.ErrUserBanned), errors.Is(err, service.ErrMascotOnly):
			respondServiceError(w, http.StatusForbidden, err)
		default:
			log.Printf("[SendMascotHeartbeat] Heartbeat error (userID=%s): %v", userID, err)
			RespondError(w, http.StatusInternalServerError, "Failed to record the heartbeat")
		}
		return
	}
	w.WriteHeader(http.StatusNoContent)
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
