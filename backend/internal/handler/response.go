package handler

import (
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"time"

	"eventer-map-backend/internal/imageproc"
	"eventer-map-backend/internal/middleware"
	"eventer-map-backend/internal/repository"
	"eventer-map-backend/internal/service"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

// RespondJSON converts data to JSON and sends it with the given status code.
func RespondJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if data != nil {
		json.NewEncoder(w).Encode(data)
	}
}

// RespondError sends a standardized error response.
func RespondError(w http.ResponseWriter, status int, message string) {
	RespondJSON(w, status, map[string]string{"error": message})
}

// RespondErrorCode writes an error with a machine-readable code so clients can localize the message.
func RespondErrorCode(w http.ResponseWriter, status int, code string, message string) {
	RespondJSON(w, status, map[string]string{"error": message, "code": code})
}

// serviceErrorCodes lists the service errors whose reason the user needs to see.
var serviceErrorCodes = []struct {
	err  error
	code string
}{
	{service.ErrUserBanned, "USER_BANNED"},
	{service.ErrSelfVoteNotAllowed, "SELF_VOTE_NOT_ALLOWED"},
	{service.ErrCreditVoteClosed, "CREDIT_VOTE_CLOSED"},
	{service.ErrModificationAlreadyResolved, "MODIFICATION_ALREADY_RESOLVED"},
	{service.ErrEntityNotOfficial, "ENTITY_NOT_OFFICIAL"},
	{service.ErrInvalidEventSchedule, "INVALID_EVENT_SCHEDULE"},
	{service.ErrEntityInUse, "ENTITY_IN_USE"},
	{service.ErrNotAttendee, "NOT_ATTENDEE"},
	{service.ErrCannotRecommendOwnThread, "CANNOT_RECOMMEND_OWN_THREAD"},
	{service.ErrNicknameExists, "NICKNAME_EXISTS"},
	{service.ErrInvalidCurrentPassword, "INVALID_CURRENT_PASSWORD"},
	{service.ErrGoogleAccountConflict, "GOOGLE_ACCOUNT_CONFLICT"},
	{imageproc.ErrUnsupportedImage, "INVALID_IMAGE_FORMAT"},
	{imageproc.ErrImageTooLarge, "IMAGE_DIMENSIONS_TOO_LARGE"},
}

// respondServiceError writes err, adding its code when the client has a localized message for it.
func respondServiceError(w http.ResponseWriter, status int, err error) {
	for _, e := range serviceErrorCodes {
		if errors.Is(err, e.err) {
			RespondErrorCode(w, status, e.code, err.Error())
			return
		}
	}
	RespondError(w, status, err.Error())
}

// ParseJSON decodes JSON from the request body.
func ParseJSON(r *http.Request, v interface{}) error {
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(v)
}

func optionalUserID(r *http.Request) (uuid.UUID, bool) {
	id, ok := r.Context().Value(middleware.UserIDKey).(uuid.UUID)
	if !ok || id == uuid.Nil {
		return uuid.Nil, false
	}
	return id, true
}

func requireUserID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, ok := optionalUserID(r)
	if !ok {
		RespondError(w, http.StatusUnauthorized, "user not authenticated")
		return uuid.Nil, false
	}
	return id, true
}

// maxPageLimit is the largest page any list endpoint serves (services may cap lower).
const maxPageLimit = 200

// parseLimitOffset clamps limit to [1, maxPageLimit] and offset to [0, MaxInt32].
func parseLimitOffset(limitPtr, offsetPtr *int, defaultLimit int32) (int32, int32) {
	limit := defaultLimit
	if limitPtr != nil && *limitPtr > 0 {
		limit = int32(min(*limitPtr, maxPageLimit))
	}
	var offset int32
	if offsetPtr != nil && *offsetPtr > 0 {
		offset = int32(min(*offsetPtr, math.MaxInt32))
	}
	return limit, offset
}

func nullableStringPtr(s string) *string {
	if s == "" {
		return nil
	}
	v := s
	return &v
}

func nullableNonEmptyStringPtr(ns sql.NullString) *string {
	if !ns.Valid || ns.String == "" {
		return nil
	}
	v := ns.String
	return &v
}

func nullableTimePtr(nt sql.NullTime) *time.Time {
	if !nt.Valid {
		return nil
	}
	t := nt.Time
	return &t
}

func nullableUUIDPtr(nu uuid.NullUUID) *openapi_types.UUID {
	if !nu.Valid {
		return nil
	}
	id := openapi_types.UUID(nu.UUID)
	return &id
}

func averageRating(sum float64, count int32) *float64 {
	if count <= 0 {
		return nil
	}
	avg := sum / float64(count)
	return &avg
}

func mapUserProfileSummary(id uuid.UUID, displayName string, createdAt time.Time) UserProfile {
	uid := openapi_types.UUID(id)
	name := displayName
	t := createdAt
	return UserProfile{
		Id:          &uid,
		DisplayName: &name,
		CreatedAt:   &t,
	}
}

func mapArtistSummary(a repository.Artist) ArtistSummary {
	id := openapi_types.UUID(a.ID)
	name := a.OfficialName
	st := ArtistSummaryStatus(a.Status)
	return ArtistSummary{
		Id:             &id,
		OfficialName:   &name,
		Hiragana:       nullableNonEmptyStringPtr(a.Hiragana),
		Disambiguation: nullableNonEmptyStringPtr(a.Disambiguation),
		Rating:         averageRating(a.RatingSum, a.RatingCount),
		Status:         &st,
	}
}

func mapVenueSummary(id uuid.UUID, officialName, address string, lat, lng, ratingSum float64, ratingCount int32, status string) VenueSummary {
	vid := openapi_types.UUID(id)
	name := officialName
	addr := address
	la := lat
	ln := lng
	st := VenueSummaryStatus(status)
	return VenueSummary{
		Id:           &vid,
		OfficialName: &name,
		Address:      &addr,
		Latitude:     &la,
		Longitude:    &ln,
		Rating:       averageRating(ratingSum, ratingCount),
		Status:       &st,
	}
}
