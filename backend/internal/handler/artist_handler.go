package handler

import (
	"errors"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"strings"

	"eventer-map-backend/internal/repository"
	"eventer-map-backend/internal/service"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

const maxArtistProfileImageSize = 5 << 20

type apiError struct {
	status  int
	code    string
	message string
}

func (e *apiError) respond(w http.ResponseWriter) {
	if e.code == "" {
		RespondError(w, e.status, e.message)
		return
	}
	RespondErrorCode(w, e.status, e.code, e.message)
}

func (e *apiError) Error() string {
	return e.message
}

func parseOptionalProfileImage(r *http.Request) (multipart.File, string, *apiError) {
	file, header, err := r.FormFile("profileImage")
	if err != nil {
		if errors.Is(err, http.ErrMissingFile) {
			return nil, "", nil
		}
		return nil, "", &apiError{status: http.StatusBadRequest, message: "Invalid profileImage upload"}
	}

	if header.Size > maxArtistProfileImageSize {
		_ = file.Close()
		return nil, "", &apiError{status: http.StatusBadRequest, code: "IMAGE_TOO_LARGE", message: "profileImage must be 5MB or smaller"}
	}

	// Inspect magic bytes (up to 512 bytes) to verify actual image format
	var sniffBuf [512]byte
	n, readErr := io.ReadFull(file, sniffBuf[:])
	if readErr != nil && readErr != io.EOF && readErr != io.ErrUnexpectedEOF {
		_ = file.Close()
		return nil, "", &apiError{status: http.StatusBadRequest, message: "Failed to read profileImage"}
	}
	detectedType := http.DetectContentType(sniffBuf[:n])
	if detectedType != "image/jpeg" && detectedType != "image/png" {
		_ = file.Close()
		return nil, "", &apiError{status: http.StatusBadRequest, code: "INVALID_IMAGE_FORMAT", message: "profileImage must be a valid JPG or PNG image"}
	}
	if _, seekErr := file.Seek(0, io.SeekStart); seekErr != nil {
		_ = file.Close()
		return nil, "", &apiError{status: http.StatusInternalServerError, message: "Failed to process profileImage"}
	}

	return file, detectedType, nil
}

func mapArtistToResponse(a *repository.Artist) Artist {
	id := openapi_types.UUID(a.ID)
	name := a.OfficialName
	gen := ArtistGender(a.Gender)
	st := ArtistStatus(a.Status)
	ratingCount := int(a.RatingCount)
	creditScore := int(a.CreditScore)
	creditCount := int(a.CreditCount)

	return Artist{
		Id:              &id,
		OfficialName:    &name,
		Hiragana:        nullableNonEmptyStringPtr(a.Hiragana),
		Disambiguation:  nullableNonEmptyStringPtr(a.Disambiguation),
		Gender:          &gen,
		ProfileImageUrl: nullableNonEmptyStringPtr(a.ProfileImageUrl),
		Rating:          averageRating(a.RatingSum, a.RatingCount),
		RatingCount:     &ratingCount,
		Status:          &st,
		AuthorId:        nullableUUIDPtr(a.AuthorID),
		CreditScore:     &creditScore,
		CreditCount:     &creditCount,
		HighCreditSince: nullableTimePtr(a.HighCreditSince),
		LowCreditSince:  nullableTimePtr(a.LowCreditSince),
	}
}

// GetArtists implements the GET /artists endpoint
func (s *Server) GetArtists(w http.ResponseWriter, r *http.Request, params GetArtistsParams) {
	if s.services.Credit != nil {
		s.services.Credit.MaybeProcessSustainedLifecycle(r.Context())
	}
	limit, _ := parseLimitOffset(params.Limit, nil, service.DefaultArtistLimit)
	status := ""
	if params.Status != nil {
		status = string(*params.Status)
	}
	nameKeyword := ""
	if params.Query != nil {
		nameKeyword = *params.Query
	}

	artists, err := s.services.Artist.ListArtists(r.Context(), limit, status, nameKeyword, uuid.Nil)
	if err != nil {
		log.Printf("[GetArtists] ListArtists error: %v", err)
		RespondError(w, http.StatusInternalServerError, "Failed to retrieve artists")
		return
	}

	summaries := make([]ArtistSummary, 0, len(artists))
	for _, a := range artists {
		summaries = append(summaries, mapArtistSummary(a))
	}

	RespondJSON(w, http.StatusOK, summaries)
}

// PostArtists implements the POST /artists endpoint
func (s *Server) PostArtists(w http.ResponseWriter, r *http.Request) {
	myID, ok := requireUserID(w, r)
	if !ok {
		return
	}

	if err := r.ParseMultipartForm(maxArtistProfileImageSize); err != nil {
		RespondError(w, http.StatusBadRequest, "Invalid form data")
		return
	}

	officialName := strings.TrimSpace(r.FormValue("officialName"))
	gender := ArtistInputGender(strings.TrimSpace(r.FormValue("gender")))
	if officialName == "" || !gender.Valid() {
		RespondError(w, http.StatusBadRequest, "officialName and valid gender (MALE, FEMALE, MIXED, UNKNOWN) are required")
		return
	}

	input := service.CreateArtistInput{
		OfficialName: officialName,
		Gender:       string(gender),
		AuthorID:     myID,
	}

	if file, contentType, imgErr := parseOptionalProfileImage(r); imgErr != nil {
		imgErr.respond(w)
		return
	} else if file != nil {
		defer file.Close()
		input.ProfileImage = file
		input.ProfileImageContentType = contentType
	}

	if h := strings.TrimSpace(r.FormValue("hiragana")); h != "" {
		input.Hiragana = &h
	}
	if d := strings.TrimSpace(r.FormValue("disambiguation")); d != "" {
		if len([]rune(d)) > 100 {
			RespondError(w, http.StatusBadRequest, "disambiguation must be 100 characters or fewer")
			return
		}
		input.Disambiguation = &d
	}

	created, err := s.services.Artist.CreateArtist(r.Context(), input)
	if err != nil {
		if errors.Is(err, service.ErrBotNotAllowed) {
			RespondErrorCode(w, http.StatusForbidden, "BOT_NOT_ALLOWED", err.Error())
			return
		}
		if errors.Is(err, service.ErrUserBanned) {
			respondServiceError(w, http.StatusForbidden, err)
			return
		}
		log.Printf("[PostArtists] CreateArtist error (officialName=%q, authorID=%s): %v", input.OfficialName, input.AuthorID, err)
		RespondError(w, http.StatusInternalServerError, "Failed to create artist")
		return
	}

	RespondJSON(w, http.StatusCreated, mapArtistToResponse(created))
}

// GetArtistsArtistId implements the GET /artists/{artistId} endpoint
func (s *Server) GetArtistsArtistId(w http.ResponseWriter, r *http.Request, artistId uuid.UUID) {
	if s.services.Credit != nil {
		s.services.Credit.MaybeProcessSustainedLifecycle(r.Context())
	}
	artist, err := s.services.Artist.GetArtist(r.Context(), artistId)
	if err != nil {
		if errors.Is(err, service.ErrNotFound) {
			RespondError(w, http.StatusNotFound, "Artist not found")
			return
		}
		log.Printf("[GetArtistsArtistId] error: %v", err)
		RespondError(w, http.StatusInternalServerError, "Failed to get artist")
		return
	}

	resp := mapArtistToResponse(artist)
	if userID, ok := optionalUserID(r); ok && s.services.Credit != nil {
		myCredit := ArtistMyCreditScore(s.services.Credit.GetUserEntityCreditVote(r.Context(), "ARTIST", artistId, userID))
		resp.MyCreditScore = &myCredit
	}

	RespondJSON(w, http.StatusOK, resp)
}

// PostArtistsArtistIdFollow implements the POST /artists/{artistId}/follow endpoint
func (s *Server) PostArtistsArtistIdFollow(w http.ResponseWriter, r *http.Request, artistId uuid.UUID) {
	myID, ok := requireUserID(w, r)
	if !ok {
		return
	}
	if err := s.services.Artist.FollowArtist(r.Context(), myID, artistId); err != nil {
		log.Printf("[PostArtistsArtistIdFollow] FollowArtist error (userID=%s, artistID=%s): %v", myID, artistId, err)
		RespondError(w, http.StatusInternalServerError, "Failed to follow artist")
		return
	}
	RespondJSON(w, http.StatusOK, map[string]string{"message": "Followed successfully"})
}

// DeleteArtistsArtistIdFollow implements the DELETE /artists/{artistId}/follow endpoint
func (s *Server) DeleteArtistsArtistIdFollow(w http.ResponseWriter, r *http.Request, artistId uuid.UUID) {
	myID, ok := requireUserID(w, r)
	if !ok {
		return
	}
	if err := s.services.Artist.UnfollowArtist(r.Context(), myID, artistId); err != nil {
		log.Printf("[DeleteArtistsArtistIdFollow] UnfollowArtist error (userID=%s, artistID=%s): %v", myID, artistId, err)
		RespondError(w, http.StatusInternalServerError, "Failed to unfollow artist")
		return
	}
	RespondJSON(w, http.StatusOK, map[string]string{"message": "Unfollowed successfully"})
}

// GetArtistsArtistIdFollowers implements the GET /artists/{artistId}/followers endpoint
func (s *Server) GetArtistsArtistIdFollowers(w http.ResponseWriter, r *http.Request, artistId uuid.UUID, params GetArtistsArtistIdFollowersParams) {
	limit, offset := parseLimitOffset(params.Limit, params.Offset, 20)

	followers, err := s.services.Artist.ListArtistFollowers(r.Context(), artistId, limit, offset)
	if err != nil {
		log.Printf("[GetArtistsArtistIdFollowers] ListArtistFollowers error (artistID=%s): %v", artistId, err)
		RespondError(w, http.StatusInternalServerError, "Failed to retrieve followers")
		return
	}

	response := make([]UserProfile, 0, len(followers))
	for _, f := range followers {
		response = append(response, mapUserProfileSummary(f.ID, f.DisplayName, f.CreatedAt))
	}
	RespondJSON(w, http.StatusOK, response)
}

// PutArtistsArtistId implements the PUT /artists/{artistId} endpoint
func (s *Server) PutArtistsArtistId(w http.ResponseWriter, r *http.Request, artistId openapi_types.UUID) {
	myID, ok := requireUserID(w, r)
	if !ok {
		return
	}
	if err := r.ParseMultipartForm(maxArtistProfileImageSize); err != nil {
		RespondError(w, http.StatusBadRequest, "Invalid form data")
		return
	}
	officialName := strings.TrimSpace(r.FormValue("officialName"))
	gender := ArtistInputGender(strings.TrimSpace(r.FormValue("gender")))
	if officialName == "" {
		RespondError(w, http.StatusBadRequest, "officialName is required")
		return
	}
	if !gender.Valid() {
		RespondError(w, http.StatusBadRequest, "gender must be MALE, FEMALE, MIXED or UNKNOWN")
		return
	}
	hiragana := strings.TrimSpace(r.FormValue("hiragana"))
	disambiguation := strings.TrimSpace(r.FormValue("disambiguation"))
	if len([]rune(disambiguation)) > 100 {
		RespondError(w, http.StatusBadRequest, "disambiguation must be 100 characters or fewer")
		return
	}
	input := service.CreateArtistInput{
		OfficialName:   officialName,
		Gender:         string(gender),
		Hiragana:       &hiragana,
		Disambiguation: &disambiguation,
		AuthorID:       myID,
	}
	if file, contentType, imgErr := parseOptionalProfileImage(r); imgErr != nil {
		imgErr.respond(w)
		return
	} else if file != nil {
		defer file.Close()
		input.ProfileImage = file
		input.ProfileImageContentType = contentType
	}
	updated, err := s.services.Artist.UpdateArtist(r.Context(), uuid.UUID(artistId), input)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrUserBanned), errors.Is(err, service.ErrForbidden):
			respondServiceError(w, http.StatusForbidden, err)
		case errors.Is(err, service.ErrNotFound):
			RespondError(w, http.StatusNotFound, "Artist not found")
		default:
			log.Printf("[PutArtistsArtistId] UpdateArtist error (artistID=%s, actorID=%s): %v", artistId, myID, err)
			RespondError(w, http.StatusInternalServerError, "Failed to update artist")
		}
		return
	}
	RespondJSON(w, http.StatusOK, mapArtistToResponse(updated))
}

// DeleteArtistsArtistId implements the DELETE /artists/{artistId} endpoint
func (s *Server) DeleteArtistsArtistId(w http.ResponseWriter, r *http.Request, artistId openapi_types.UUID) {
	myID, ok := requireUserID(w, r)
	if !ok {
		return
	}
	if err := s.services.Artist.DeleteArtist(r.Context(), uuid.UUID(artistId), myID); err != nil {
		switch {
		case errors.Is(err, service.ErrUserBanned), errors.Is(err, service.ErrForbidden):
			respondServiceError(w, http.StatusForbidden, err)
		case errors.Is(err, service.ErrEntityInUse):
			respondServiceError(w, http.StatusConflict, err)
		case errors.Is(err, service.ErrNotFound):
			RespondError(w, http.StatusNotFound, "Artist not found")
		default:
			RespondError(w, http.StatusInternalServerError, "Failed to delete artist")
		}
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// PostArtistsArtistIdApprove implements the POST /artists/{artistId}/approve endpoint
func (s *Server) PostArtistsArtistIdApprove(w http.ResponseWriter, r *http.Request, artistId openapi_types.UUID) {
	myID, ok := requireUserID(w, r)
	if !ok {
		return
	}
	approved, err := s.services.Artist.ApproveArtist(r.Context(), uuid.UUID(artistId), myID)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrUserBanned), errors.Is(err, service.ErrForbidden):
			respondServiceError(w, http.StatusForbidden, err)
		case errors.Is(err, service.ErrNotFound):
			RespondError(w, http.StatusNotFound, "Artist not found")
		default:
			RespondError(w, http.StatusInternalServerError, "Failed to approve artist")
		}
		return
	}
	RespondJSON(w, http.StatusOK, mapArtistToResponse(approved))
}

// DeleteArtistProfileImage implements the DELETE /artists/{artistId}/profile-image endpoint
func (s *Server) DeleteArtistProfileImage(w http.ResponseWriter, r *http.Request, artistId openapi_types.UUID) {
	myID, ok := requireUserID(w, r)
	if !ok {
		return
	}
	if err := s.services.Artist.ClearArtistProfileImage(r.Context(), uuid.UUID(artistId), myID); err != nil {
		switch {
		case errors.Is(err, service.ErrUserBanned), errors.Is(err, service.ErrForbidden):
			respondServiceError(w, http.StatusForbidden, err)
		case errors.Is(err, service.ErrNotFound):
			RespondError(w, http.StatusNotFound, "Artist not found")
		default:
			RespondError(w, http.StatusInternalServerError, "Failed to delete artist profile image")
		}
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
