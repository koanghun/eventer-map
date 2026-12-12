package handler

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"eventer-map-backend/internal/repository"
	"eventer-map-backend/internal/service"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

var eventDateLocation = time.FixedZone("UTC+9", 9*60*60)

const unsetTimeSentinelSecond = 59

func isUnsetEventTime(t time.Time) bool {
	return t.IsZero() || t.Second() == unsetTimeSentinelSecond
}

func extractEventDateAndTimes(opening sql.NullTime, start, end time.Time) (*string, *time.Time, *time.Time, *time.Time) {
	var dateStr *string
	if !start.IsZero() {
		d := start.In(eventDateLocation).Format("2006-01-02")
		dateStr = &d
	} else if opening.Valid && !opening.Time.IsZero() {
		d := opening.Time.In(eventDateLocation).Format("2006-01-02")
		dateStr = &d
	} else if !end.IsZero() {
		d := end.In(eventDateLocation).Format("2006-01-02")
		dateStr = &d
	}

	var openingPtr *time.Time
	if opening.Valid && !isUnsetEventTime(opening.Time) {
		t := opening.Time
		openingPtr = &t
	}

	var startPtr *time.Time
	if !isUnsetEventTime(start) {
		t := start
		startPtr = &t
	}

	var endPtr *time.Time
	if !isUnsetEventTime(end) {
		t := end
		endPtr = &t
	}

	return dateStr, openingPtr, startPtr, endPtr
}

// eventTypeAndEndDate 는 이벤트 종류와 종료일을 응답 필드로 변환합니다. 단일 이벤트의 종료일은 개최일과 같습니다.
func eventTypeAndEndDate(eventType string, date *string, end time.Time) (*EventType, *string) {
	t := EventType(eventType)
	if t != PERIOD {
		t = SINGLE
		return &t, date
	}
	d := end.In(eventDateLocation).Format("2006-01-02")
	return &t, &d
}

func eventCategoryPtr(c string) *EventCategory {
	ec := EventCategory(c)
	if !ec.Valid() {
		ec = OTHER
	}
	return &ec
}

// activeUltraOrange 는 효과 중일 때만 울트라 오렌지 개수와 만료 시각을 반환합니다.
func activeUltraOrange(count int32, expiresAt sql.NullTime, now time.Time) (*int, *time.Time) {
	if count <= 0 || !expiresAt.Valid || !expiresAt.Time.After(now) {
		zero := 0
		return &zero, nil
	}
	c := int(count)
	t := expiresAt.Time
	return &c, &t
}

func mapEventDetailToResponse(detail *service.EventDetail) Event {
	e := detail.Event
	id := openapi_types.UUID(e.ID)
	title := e.Title
	dateStr, openingTime, startTime, endTime := extractEventDateAndTimes(e.OpeningTime, e.StartTime, e.EndTime)
	eventType, endDate := eventTypeAndEndDate(e.EventType, dateStr, e.EndTime)
	ratingSum := e.RatingSum
	ratingCount := int(e.RatingCount)
	attendeeCount := int(detail.AttendeeCount)
	status := EventStatus(e.Status)

	relatedLinks := make([]string, 0)
	if len(e.RelatedLinks) > 0 {
		relatedLinks = e.RelatedLinks
	}

	var venueSummary *VenueSummary
	if detail.Venue != nil {
		v := detail.Venue
		vs := mapVenueSummary(v.ID, v.OfficialName, v.Address, v.Latitude, v.Longitude, v.RatingSum, v.RatingCount, v.Status)
		venueSummary = &vs
	}

	artistSummaries := make([]ArtistSummary, 0, len(detail.Artists))
	for _, a := range detail.Artists {
		artistSummaries = append(artistSummaries, mapArtistSummary(a))
	}

	var myRating *int
	if detail.MyRating != nil {
		r := int(*detail.MyRating)
		myRating = &r
	}

	creditScore := int(e.CreditScore)
	creditCount := int(e.CreditCount)
	ultraOrangeCount, ultraOrangeExpiresAt := activeUltraOrange(e.UltraOrangeCount, e.UltraOrangeExpiresAt, time.Now())

	return Event{
		Id:              &id,
		Title:           &title,
		Venue:           venueSummary,
		Artists:         &artistSummaries,
		Date:            dateStr,
		EventType:       eventType,
		Category:        eventCategoryPtr(e.Category),
		EndDate:         endDate,
		OpeningTime:     openingTime,
		StartTime:       startTime,
		EndTime:         endTime,
		RelatedLinks:    &relatedLinks,
		RatingSum:       &ratingSum,
		RatingCount:     &ratingCount,
		MyRating:        myRating,
		AttendeeCount:   &attendeeCount,
		Status:          &status,
		AuthorId:        nullableUUIDPtr(e.AuthorID),
		CreditScore:     &creditScore,
		CreditCount:     &creditCount,
		HighCreditSince: nullableTimePtr(e.HighCreditSince),
		LowCreditSince:  nullableTimePtr(e.LowCreditSince),

		UltraOrangeCount:     ultraOrangeCount,
		UltraOrangeExpiresAt: ultraOrangeExpiresAt,
	}
}

func mapListEventRowToSummary(row repository.ListEventsRow) EventSummary {
	id := openapi_types.UUID(row.ID)
	title := row.Title
	dateStr, _, startTime, endTime := extractEventDateAndTimes(sql.NullTime{}, row.StartTime, row.EndTime)
	eventType, endDate := eventTypeAndEndDate(row.EventType, dateStr, row.EndTime)
	attendeeCount := int(row.AttendeeCount)
	status := EventSummaryStatus(row.Status)
	ultraOrangeCount, ultraOrangeExpiresAt := activeUltraOrange(row.UltraOrangeCount, row.UltraOrangeExpiresAt, time.Now())

	var lat, lng *float64
	if row.VenueID.Valid {
		l1 := row.Latitude
		l2 := row.Longitude
		lat = &l1
		lng = &l2
	}

	return EventSummary{
		Id:                       &id,
		Title:                    &title,
		VenueId:                  nullableUUIDPtr(row.VenueID),
		VenueName:                nullableStringPtr(row.VenueName),
		Latitude:                 lat,
		Longitude:                lng,
		Date:                     dateStr,
		EventType:                eventType,
		Category:                 eventCategoryPtr(row.Category),
		EndDate:                  endDate,
		StartTime:                startTime,
		EndTime:                  endTime,
		Rating:                   averageRating(row.RatingSum, row.RatingCount),
		AttendeeCount:            &attendeeCount,
		TopArtistName:            nullableStringPtr(row.TopArtistName),
		TopArtistProfileImageUrl: nullableStringPtr(row.TopArtistProfileImageUrl),
		Status:                   &status,
		UltraOrangeCount:         ultraOrangeCount,
		UltraOrangeExpiresAt:     ultraOrangeExpiresAt,
	}
}

// GetEvents implements the GET /events endpoint
func (s *Server) GetEvents(w http.ResponseWriter, r *http.Request, params GetEventsParams) {
	limit, _ := parseLimitOffset(params.Limit, nil, service.DefaultEventLimit)
	filter := service.ListEventsFilter{
		MinLat:   params.MinLat,
		MaxLat:   params.MaxLat,
		MinLng:   params.MinLng,
		MaxLng:   params.MaxLng,
		Limit:    limit,
		VenueID:  params.VenueId,
		ArtistID: params.ArtistId,
	}

	isFollowingArtists := params.FollowingArtists != nil && *params.FollowingArtists
	if isFollowingArtists {
		if params.MyAction != nil {
			RespondError(w, http.StatusBadRequest, "Cannot combine myAction and followingArtists")
			return
		}
		if params.ArtistId != nil {
			RespondError(w, http.StatusBadRequest, "Cannot combine artistId and followingArtists")
			return
		}
		userID, ok := requireUserID(w, r)
		if !ok {
			return
		}
		filter.UserID = &userID
		filter.FollowingArtists = true
	}

	if params.CreatedAfter != nil {
		if !isFollowingArtists {
			RespondError(w, http.StatusBadRequest, "createdAfter can only be used with followingArtists=true")
			return
		}
		filter.CreatedAfter = params.CreatedAfter
	}

	if params.MyAction != nil {
		if !params.MyAction.Valid() {
			RespondError(w, http.StatusBadRequest, "Invalid myAction parameter")
			return
		}
		userID, ok := requireUserID(w, r)
		if !ok {
			return
		}
		var actionStatus int32
		switch *params.MyAction {
		case Bookmarked:
			actionStatus = 1
		case Attending:
			actionStatus = 2
		}
		filter.UserID = &userID
		filter.ActionStatus = &actionStatus
	}

	if params.Status != nil {
		statusStr := string(*params.Status)
		filter.Status = &statusStr
	}

	if params.Category != nil {
		for _, c := range *params.Category {
			if !c.Valid() {
				RespondError(w, http.StatusBadRequest, "Invalid category parameter")
				return
			}
			filter.Categories = append(filter.Categories, string(c))
		}
	}

	if params.StartDate != nil {
		d := params.StartDate.Time
		startFrom := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, eventDateLocation)
		filter.StartTimeFrom = &startFrom
	}

	if params.EndDate != nil {
		d := params.EndDate.Time
		endTo := time.Date(d.Year(), d.Month(), d.Day(), 23, 59, 59, 999999999, eventDateLocation)
		filter.StartTimeTo = &endTo
	}

	if params.TimeRange != nil {
		now := time.Now().UTC()
		switch *params.TimeRange {
		case Upcoming:
			if filter.StartTimeFrom == nil {
				filter.StartTimeFrom = &now
			}
		case Past:
			if filter.StartTimeTo == nil {
				filter.StartTimeTo = &now
			}
		}
	}

	rows, hasMore, err := s.services.Event.ListEvents(r.Context(), filter)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrMyActionAuthRequired), errors.Is(err, service.ErrFollowingArtistsAuthRequired):
			RespondError(w, http.StatusUnauthorized, "user not authenticated")
		case errors.Is(err, service.ErrInvalidActionStatus), errors.Is(err, service.ErrConflictingEventFilters):
			respondServiceError(w, http.StatusBadRequest, err)
		default:
			log.Printf("[GetEvents] ListEvents error: %v", err)
			RespondError(w, http.StatusInternalServerError, "Failed to retrieve events")
		}
		return
	}

	summaries := make([]EventSummary, 0, len(rows))
	for _, row := range rows {
		summaries = append(summaries, mapListEventRowToSummary(row))
	}

	RespondJSON(w, http.StatusOK, EventListResponse{
		Events:  &summaries,
		HasMore: &hasMore,
	})
}

// GetEventsEventId implements the GET /events/{eventId} endpoint
func (s *Server) GetEventsEventId(w http.ResponseWriter, r *http.Request, eventId uuid.UUID) {
	if s.services.Credit != nil {
		s.services.Credit.MaybeProcessSustainedLifecycle(r.Context())
	}
	detail, err := s.services.Event.GetEventDetail(r.Context(), eventId)
	if err != nil {
		if errors.Is(err, service.ErrNotFound) {
			RespondError(w, http.StatusNotFound, "Event not found")
			return
		}
		log.Printf("[GetEventsEventId] error: %v", err)
		RespondError(w, http.StatusInternalServerError, "Failed to get event")
		return
	}

	resp := mapEventDetailToResponse(detail)
	if userID, ok := optionalUserID(r); ok {
		if rating, err := s.services.Event.GetUserRating(r.Context(), eventId, userID); err == nil && rating != nil {
			r := int(*rating)
			resp.MyRating = &r
		}
		if s.services.Credit != nil {
			myCredit := EventMyCreditScore(s.services.Credit.GetUserEntityCreditVote(r.Context(), "EVENT", eventId, userID))
			resp.MyCreditScore = &myCredit
		}
	}

	RespondJSON(w, http.StatusOK, resp)
}

func parseEventMultipartInput(r *http.Request, authorID uuid.UUID) (service.CreateEventInput, string) {
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		return service.CreateEventInput{}, "Invalid form data"
	}

	title := strings.TrimSpace(r.FormValue("title"))
	if title == "" {
		return service.CreateEventInput{}, "title is required"
	}

	venueIDStr := strings.TrimSpace(r.FormValue("venueId"))
	venueID, err := uuid.Parse(venueIDStr)
	if err != nil || venueID == uuid.Nil {
		return service.CreateEventInput{}, "valid venueId is required"
	}

	var parsedDate time.Time
	hasDate := false
	if dateStr := strings.TrimSpace(r.FormValue("date")); dateStr != "" {
		d, err := time.ParseInLocation("2006-01-02", dateStr, eventDateLocation)
		if err != nil {
			return service.CreateEventInput{}, "invalid date"
		}
		parsedDate = d
		hasDate = true
	}

	var openingTime *time.Time
	if openingTimeStr := strings.TrimSpace(r.FormValue("openingTime")); openingTimeStr != "" {
		t, err := time.Parse(time.RFC3339, openingTimeStr)
		if err != nil {
			return service.CreateEventInput{}, "invalid openingTime"
		}
		truncated := t.Truncate(time.Minute)
		openingTime = &truncated
	}

	var startTimeVal time.Time
	hasStartTime := false
	if startTimeStr := strings.TrimSpace(r.FormValue("startTime")); startTimeStr != "" {
		t, err := time.Parse(time.RFC3339, startTimeStr)
		if err != nil {
			return service.CreateEventInput{}, "invalid startTime"
		}
		startTimeVal = t.Truncate(time.Minute)
		hasStartTime = true
	}

	var endTimeVal time.Time
	hasEndTime := false
	if endTimeStr := strings.TrimSpace(r.FormValue("endTime")); endTimeStr != "" {
		t, err := time.Parse(time.RFC3339, endTimeStr)
		if err != nil {
			return service.CreateEventInput{}, "invalid endTime"
		}
		endTimeVal = t.Truncate(time.Minute)
		hasEndTime = true
	}

	category := strings.TrimSpace(r.FormValue("category"))
	if category != "" && !EventCategory(category).Valid() {
		return service.CreateEventInput{}, "invalid category"
	}

	eventType := service.EventTypeSingle
	if raw := strings.TrimSpace(r.FormValue("eventType")); raw != "" {
		if !EventType(raw).Valid() {
			return service.CreateEventInput{}, "invalid eventType"
		}
		eventType = raw
	}

	if eventType == service.EventTypePeriod {
		if !hasDate {
			return service.CreateEventInput{}, "date is required for PERIOD events"
		}
		endDateStr := strings.TrimSpace(r.FormValue("endDate"))
		if endDateStr == "" {
			return service.CreateEventInput{}, "endDate is required for PERIOD events"
		}
		endDate, err := time.ParseInLocation("2006-01-02", endDateStr, eventDateLocation)
		if err != nil {
			return service.CreateEventInput{}, "invalid endDate"
		}
		if endDate.Before(parsedDate) {
			return service.CreateEventInput{}, "endDate must not be before date"
		}
		startTimeVal = periodBoundary(parsedDate, startTimeVal, hasStartTime, 0, 0)
		endTimeVal = periodBoundary(endDate, endTimeVal, hasEndTime, 23, 59)
		if hasStartTime && hasEndTime && !endTimeVal.After(startTimeVal) {
			return service.CreateEventInput{}, "endTime must be after startTime"
		}
		openingTime = nil
	} else {
		var validationErr string
		startTimeVal, endTimeVal, validationErr = resolveSingleEventTimes(parsedDate, hasDate, openingTime, startTimeVal, hasStartTime, endTimeVal, hasEndTime)
		if validationErr != "" {
			return service.CreateEventInput{}, validationErr
		}
	}

	var artistIDs []uuid.UUID
	if r.MultipartForm != nil {
		for _, rawID := range r.MultipartForm.Value["artistIds"] {
			trimmed := strings.TrimSpace(rawID)
			if trimmed == "" {
				continue
			}
			parsedID, err := uuid.Parse(trimmed)
			if err != nil {
				return service.CreateEventInput{}, "invalid artistIds"
			}
			artistIDs = append(artistIDs, parsedID)
		}
	}

	var relatedLinks []string
	if r.MultipartForm != nil {
		for _, rawLink := range r.MultipartForm.Value["relatedLinks"] {
			if trimmed := strings.TrimSpace(rawLink); trimmed != "" {
				relatedLinks = append(relatedLinks, trimmed)
			}
		}
	}

	return service.CreateEventInput{
		Title:        title,
		VenueID:      venueID,
		ArtistIDs:    artistIDs,
		OpeningTime:  openingTime,
		StartTime:    startTimeVal,
		EndTime:      endTimeVal,
		RelatedLinks: relatedLinks,
		AuthorID:     authorID,
		EventType:    eventType,
		Category:     category,
	}, ""
}

// periodBoundary 는 기간 이벤트의 경계 시각(날짜 + 개점/폐점 시각, JST)을 만듭니다. 시각이 없으면 sentinel 초를 씁니다.
func periodBoundary(date, clock time.Time, hasClock bool, unsetHour, unsetMinute int) time.Time {
	y, m, d := date.Date()
	if !hasClock {
		return time.Date(y, m, d, unsetHour, unsetMinute, unsetTimeSentinelSecond, 0, eventDateLocation)
	}
	c := clock.In(eventDateLocation)
	return time.Date(y, m, d, c.Hour(), c.Minute(), 0, 0, eventDateLocation)
}

func resolveSingleEventTimes(parsedDate time.Time, hasDate bool, openingTime *time.Time, startTimeVal time.Time, hasStartTime bool, endTimeVal time.Time, hasEndTime bool) (time.Time, time.Time, string) {
	var baseDate time.Time
	switch {
	case hasDate:
		baseDate = parsedDate
	case hasStartTime:
		baseDate = startTimeVal.In(eventDateLocation)
	case openingTime != nil:
		baseDate = openingTime.In(eventDateLocation)
	case hasEndTime:
		baseDate = endTimeVal.In(eventDateLocation)
	default:
		return time.Time{}, time.Time{}, "date or startTime is required"
	}

	year, month, day := baseDate.Date()

	if !hasStartTime {
		startTimeVal = time.Date(year, month, day, 0, 0, unsetTimeSentinelSecond, 0, eventDateLocation)
	}

	if !hasEndTime {
		ey, em, ed := year, month, day
		if hasStartTime {
			ey, em, ed = startTimeVal.In(eventDateLocation).Date()
		}
		endTimeVal = time.Date(ey, em, ed, 23, 59, unsetTimeSentinelSecond, 0, eventDateLocation)
	} else {
		if hasStartTime && endTimeVal.Before(startTimeVal) {
			endTimeVal = endTimeVal.Add(24 * time.Hour)
		} else if !hasStartTime && openingTime != nil && endTimeVal.Before(*openingTime) {
			endTimeVal = endTimeVal.Add(24 * time.Hour)
		} else if !hasStartTime && endTimeVal.Before(startTimeVal) {
			endTimeVal = endTimeVal.Add(24 * time.Hour)
		}
	}

	return startTimeVal, endTimeVal, ""
}

// PostEvents implements the POST /events endpoint
func (s *Server) PostEvents(w http.ResponseWriter, r *http.Request) {
	myID, ok := requireUserID(w, r)
	if !ok {
		return
	}

	input, validationErr := parseEventMultipartInput(r, myID)
	if validationErr != "" {
		RespondError(w, http.StatusBadRequest, validationErr)
		return
	}

	detail, err := s.services.Event.CreateEvent(r.Context(), input)
	if err != nil {
		if errors.Is(err, service.ErrBotNotAllowed) {
			RespondErrorCode(w, http.StatusForbidden, "BOT_NOT_ALLOWED", err.Error())
			return
		}
		if errors.Is(err, service.ErrUserBanned) {
			respondServiceError(w, http.StatusForbidden, err)
			return
		}
		log.Printf("[PostEvents] CreateEvent error (title=%q, venueID=%s, authorID=%s): %v", input.Title, input.VenueID, input.AuthorID, err)
		RespondError(w, http.StatusInternalServerError, "Failed to create event")
		return
	}

	RespondJSON(w, http.StatusCreated, mapEventDetailToResponse(detail))
}

// PutEventsEventId implements the PUT /events/{eventId} endpoint
func (s *Server) PutEventsEventId(w http.ResponseWriter, r *http.Request, eventId uuid.UUID) {
	myID, ok := requireUserID(w, r)
	if !ok {
		return
	}

	input, validationErr := parseEventMultipartInput(r, myID)
	if validationErr != "" {
		RespondError(w, http.StatusBadRequest, validationErr)
		return
	}

	detail, err := s.services.Event.UpdateEvent(r.Context(), eventId, input)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrUserBanned):
			respondServiceError(w, http.StatusForbidden, err)
		case errors.Is(err, service.ErrForbidden):
			RespondError(w, http.StatusForbidden, "Only admins can update approved events, or authors can update their own pending events")
		case errors.Is(err, service.ErrEventTypeImmutable):
			respondServiceError(w, http.StatusBadRequest, err)
		case errors.Is(err, service.ErrNotFound):
			RespondError(w, http.StatusNotFound, "Event not found")
		default:
			log.Printf("[PutEventsEventId] UpdateEvent error (eventID=%s, authorID=%s): %v", eventId, input.AuthorID, err)
			RespondError(w, http.StatusInternalServerError, "Failed to update event")
		}
		return
	}

	RespondJSON(w, http.StatusOK, mapEventDetailToResponse(detail))
}

// DeleteEventsEventId implements the DELETE /events/{eventId} endpoint
func (s *Server) DeleteEventsEventId(w http.ResponseWriter, r *http.Request, eventId openapi_types.UUID) {
	myID, ok := requireUserID(w, r)
	if !ok {
		return
	}
	if err := s.services.Event.DeleteEvent(r.Context(), uuid.UUID(eventId), myID); err != nil {
		if errors.Is(err, service.ErrUserBanned) || errors.Is(err, service.ErrForbidden) {
			respondServiceError(w, http.StatusForbidden, err)
			return
		}
		if errors.Is(err, service.ErrNotFound) {
			RespondError(w, http.StatusNotFound, "Event not found")
			return
		}
		log.Printf("[DeleteEventsEventId] DeleteEvent error (eventID=%s, userID=%s): %v", eventId, myID, err)
		RespondError(w, http.StatusInternalServerError, "Failed to delete event")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// PostEventsEventIdApprove implements the POST /events/{eventId}/approve endpoint
func (s *Server) PostEventsEventIdApprove(w http.ResponseWriter, r *http.Request, eventId openapi_types.UUID) {
	myID, ok := requireUserID(w, r)
	if !ok {
		return
	}
	detail, err := s.services.Event.ApproveEvent(r.Context(), uuid.UUID(eventId), myID)
	if err != nil {
		if errors.Is(err, service.ErrUserBanned) || errors.Is(err, service.ErrForbidden) {
			respondServiceError(w, http.StatusForbidden, err)
			return
		}
		if errors.Is(err, service.ErrNotFound) {
			RespondError(w, http.StatusNotFound, "Event not found")
			return
		}
		RespondError(w, http.StatusInternalServerError, "Failed to approve event")
		return
	}
	RespondJSON(w, http.StatusOK, mapEventDetailToResponse(detail))
}

// DeleteEventsEventIdRate implements the DELETE /events/{eventId}/rate endpoint
func (s *Server) DeleteEventsEventIdRate(w http.ResponseWriter, r *http.Request, eventId uuid.UUID) {
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}

	if err := s.services.Event.DeleteEventRating(r.Context(), eventId, userID); err != nil {
		log.Printf("[DeleteEventsEventIdRate] DeleteEventRating error (userID=%s, eventID=%s): %v", userID, eventId, err)
		RespondError(w, http.StatusInternalServerError, "Failed to delete rating")
		return
	}

	RespondJSON(w, http.StatusOK, map[string]string{"message": "Rating deleted"})
}

// PostEventsEventIdRate implements the POST /events/{eventId}/rate endpoint
func (s *Server) PostEventsEventIdRate(w http.ResponseWriter, r *http.Request, eventId uuid.UUID) {
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}

	var reqBody RatingInput
	if err := ParseJSON(r, &reqBody); err != nil {
		RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if err := s.services.Event.RateEvent(r.Context(), eventId, userID, int32(reqBody.Score)); err != nil {
		switch {
		case errors.Is(err, service.ErrInvalidScore):
			respondServiceError(w, http.StatusBadRequest, err)
		case errors.Is(err, service.ErrNotAttendee):
			respondServiceError(w, http.StatusForbidden, err)
		case errors.Is(err, service.ErrBotNotAllowed):
			RespondErrorCode(w, http.StatusForbidden, "BOT_NOT_ALLOWED", err.Error())
		default:
			log.Printf("[PostEventsEventIdRate] RateEvent error (userID=%s, eventID=%s): %v", userID, eventId, err)
			RespondError(w, http.StatusInternalServerError, "Failed to rate event")
		}
		return
	}

	RespondJSON(w, http.StatusOK, map[string]string{"message": "Rating submitted"})
}

// PutEventsEventIdAction implements the PUT /events/{eventId}/action endpoint
func (s *Server) PutEventsEventIdAction(w http.ResponseWriter, r *http.Request, eventId uuid.UUID) {
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}

	var reqBody PutEventsEventIdActionJSONRequestBody
	if err := json.NewDecoder(r.Body).Decode(&reqBody); err != nil || !reqBody.Status.Valid() {
		RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	err := s.services.Event.PutEventAction(r.Context(), userID, eventId, int32(reqBody.Status))
	if errors.Is(err, service.ErrBotNotAllowed) {
		RespondErrorCode(w, http.StatusForbidden, "BOT_NOT_ALLOWED", err.Error())
		return
	}
	if err != nil {
		log.Printf("[PutEventsEventIdAction] PutEventAction error (userID=%s, eventID=%s): %v", userID, eventId, err)
		RespondError(w, http.StatusInternalServerError, "Failed to update action")
		return
	}

	RespondJSON(w, http.StatusOK, map[string]string{"message": "Action updated"})
}

// GetEventsEventIdAttendees implements the GET /events/{eventId}/attendees endpoint
func (s *Server) GetEventsEventIdAttendees(w http.ResponseWriter, r *http.Request, eventId uuid.UUID, params GetEventsEventIdAttendeesParams) {
	myID, ok := requireUserID(w, r)
	if !ok {
		return
	}

	limit, offset := parseLimitOffset(params.Limit, params.Offset, 20)

	attendees, err := s.services.Event.GetEventAttendees(r.Context(), myID, eventId, limit, offset)
	if err != nil {
		log.Printf("[GetEventsEventIdAttendees] GetEventAttendees error (eventID=%s): %v", eventId, err)
		RespondError(w, http.StatusInternalServerError, "Failed to retrieve attendees")
		return
	}

	response := make([]UserProfile, 0, len(attendees))
	for _, a := range attendees {
		response = append(response, mapUserProfileSummary(a.ID, a.DisplayName, a.CreatedAt))
	}
	RespondJSON(w, http.StatusOK, response)
}

// PostEventsEventIdUltraOrange implements the POST /events/{eventId}/ultra-orange endpoint
func (s *Server) PostEventsEventIdUltraOrange(w http.ResponseWriter, r *http.Request, eventId openapi_types.UUID) {
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}

	var body UltraOrangeInput
	if err := ParseJSON(r, &body); err != nil || body.Amount < 1 || body.Amount > int(service.MaxUltraOrangePerUse) {
		RespondError(w, http.StatusBadRequest, "amount must be between 1 and 100")
		return
	}

	result, err := s.services.Event.UseUltraOrange(r.Context(), userID, uuid.UUID(eventId), int32(body.Amount))
	if err != nil {
		switch {
		case errors.Is(err, service.ErrInvalidUltraOrangeAmount):
			respondServiceError(w, http.StatusBadRequest, err)
		case errors.Is(err, service.ErrUserBanned):
			respondServiceError(w, http.StatusForbidden, err)
		case errors.Is(err, service.ErrMascotNotAtEvent):
			RespondErrorCode(w, http.StatusConflict, "MASCOT_NOT_AT_EVENT", err.Error())
		case errors.Is(err, service.ErrBotRateLimited):
			RespondErrorCode(w, http.StatusTooManyRequests, "BOT_RATE_LIMITED", err.Error())
		case errors.Is(err, service.ErrNotFound):
			RespondError(w, http.StatusNotFound, "Event not found")
		case errors.Is(err, service.ErrInsufficientUltraOrange):
			RespondErrorCode(w, http.StatusConflict, "INSUFFICIENT_ULTRA_ORANGE", err.Error())
		case errors.Is(err, service.ErrEventAlreadyEnded):
			RespondErrorCode(w, http.StatusConflict, "EVENT_ALREADY_ENDED", err.Error())
		case errors.Is(err, service.ErrEventNotApproved):
			RespondErrorCode(w, http.StatusConflict, "EVENT_NOT_APPROVED", err.Error())
		default:
			log.Printf("[PostEventsEventIdUltraOrange] UseUltraOrange error (userID=%s, eventID=%s): %v", userID, eventId, err)
			RespondError(w, http.StatusInternalServerError, "Failed to use ultra orange")
		}
		return
	}

	RespondJSON(w, http.StatusOK, UltraOrangeResult{
		EventId:               eventId,
		UltraOrangeCount:      int(result.Count),
		UltraOrangeExpiresAt:  result.ExpiresAt,
		RemainingUltraOranges: int(result.Remaining),
	})
}
